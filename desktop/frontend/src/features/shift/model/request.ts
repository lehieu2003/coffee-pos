import type { Schemas } from "@/platform/api";
import type { ApiError, ErrorCode } from "@/platform/errors";

/** Một việc ghi về ca, theo operation của hợp đồng. Mọi việc đều mang `Idempotency-Key`. */
export type ShiftRequest =
  | { operation: "openShift"; shift_id: null; body: Schemas["ShiftOpen"] }
  | { operation: "addCashMovement"; shift_id: string; body: Schemas["CashMovementInput"] }
  | { operation: "countShift"; shift_id: string; body: Schemas["CashCountInput"] }
  | { operation: "closeShift"; shift_id: string; body: Schemas["ShiftClose"] };

export type Operation = ShiftRequest["operation"];

/** Một việc ghi chưa rõ kết quả. */
export interface Pending {
  key: string;
  operation: Operation;
  shift_id: string | null;
  /** Nguyên văn nội dung. Gửi lại thì gửi đúng chuỗi này. */
  body: string;
  /** Lúc tạo khóa, theo giờ của máy. */
  at: string;
}

export const newPending = ({ operation, shift_id, body }: ShiftRequest, now = Date.now()): Pending => ({
  key: crypto.randomUUID(),
  operation,
  shift_id,
  body: JSON.stringify(body),
  at: new Date(now).toISOString(),
});

const day = 24 * 60 * 60 * 1000;

/**
 * Khóa đã quá cũ để gửi lại. Server giữ khóa ít nhất 7 ngày, sau đó cùng khóa có thể ghi thêm một lần. App dừng ở ngày thứ 6,
 * và dừng cả khi giờ của máy lùi về trước lúc tạo khóa hơn một ngày, vì khi đó không biết khóa đã bao lâu.
 */
export function isExpired(at: string, now = Date.now()): boolean {
  const age = now - Date.parse(at);
  return !(age > -day && age < 6 * day);
}

/** Server có thể trả các lỗi này trước khi tra khóa, nên chúng chỉ nói về chính lần gửi đó. */
const beforeKey: ErrorCode[] = ["invalid_request", "forbidden", "not_found", "payload_too_large"];

/** Server chỉ trả các lỗi này sau khi tra khóa mà không thấy, nên chưa lần gửi nào của khóa được ghi. */
const afterKey: Record<Operation, ErrorCode[]> = {
  openShift: ["shift_already_open"],
  addCashMovement: ["invalid_state"],
  countShift: ["invalid_state", "shift_has_pending_orders"],
  closeShift: ["invalid_state", "note_required"],
};

/**
 * Cho biết lỗi này nghĩa là chắc chắn chưa ghi, nên bỏ khóa được. `first` là đây là lần gửi đầu tiên của khóa. Mọi lỗi khác
 * thì giữ khóa: mất trả lời, 5xx, hết phiên, `idempotency_conflict` và mã mà bản app này chưa biết.
 */
export function isRefused(operation: Operation, { code, status }: Pick<ApiError, "code" | "status">, first: boolean) {
  if (status < 400 || status >= 500) return false;
  return afterKey[operation].includes(code) || (first && beforeKey.includes(code));
}
