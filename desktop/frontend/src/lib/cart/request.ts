import { api, ApiError, ok, type ErrorCode, type Schemas } from "@/lib/api";
import type { Pending } from "./data";

const day = 24 * 60 * 60 * 1000;

/**
 * Khóa đã quá cũ để gửi lại. Server giữ khóa ít nhất 7 ngày; sau đó cùng khóa có thể tạo thêm một đơn. App dừng ở ngày
 * thứ 6, và dừng cả khi giờ của máy lùi về trước lúc tạo khóa hơn một ngày, vì khi đó không biết khóa đã bao lâu.
 */
export function isExpired(pending: Pending): boolean {
  const age = Date.now() - Date.parse(pending.at);
  return !(age > -day && age < 6 * day);
}

/** Gửi đúng khóa và đúng chuỗi đã lưu, không dựng lại nội dung. */
export async function post(pending: Pending, signal: AbortSignal): Promise<Schemas["Order"]> {
  const common = { bodySerializer: () => pending.body, signal };
  const header = { "Idempotency-Key": pending.key };
  const path = { id: pending.order_id ?? "" };
  // `body` chỉ để đúng kiểu và để có Content-Type; `bodySerializer` mới quyết định những gì được gửi.
  const body = JSON.parse(pending.body);
  const calls = {
    createOrder: () => ok(api.POST("/v1/orders", { ...common, params: { header }, body })),
    payOrder: () => ok(api.POST("/v1/orders/{id}/payment", { ...common, params: { header, path }, body })),
    cancelOrder: () => ok(api.POST("/v1/orders/{id}/cancel", { ...common, params: { header, path }, body })),
  };
  const order = await calls[pending.operation]();
  if (typeof order?.id !== "string") throw new ApiError("internal", "Máy chủ trả lời không đúng. Hãy thử lại.", 0);
  return order;
}

// Lỗi server chỉ trả sau khi đã tra khóa mà không thấy, theo từng operation trong hợp đồng.
const refusals: Record<Pending["operation"], ErrorCode[]> = {
  createOrder: ["item_unavailable", "total_changed", "shift_required", "transfer_disabled"],
  payOrder: ["already_paid", "invalid_state", "shift_required", "transfer_disabled", "not_found"],
  cancelOrder: ["already_paid", "invalid_state", "not_found"],
};

/**
 * Cho biết `err` chứng tỏ khóa này chưa ghi gì, nên bỏ khóa được. `first` là đây là lần gửi đầu tiên của khóa.
 *
 * - **Luôn chắc chắn:** các mã nghiệp vụ trong `refusals`, và `invalid_request` có `field`. Nếu lần gửi trước đã ghi thì
 *   server trả lại kết quả cũ chứ không trả các lỗi này.
 * - **Chỉ chắc chắn ở lần gửi đầu:** `forbidden`, `payload_too_large`, và `invalid_request` không có `field` (server không
 *   đọc được nội dung). Server trả chúng trước khi tra khóa, nên ở lần gửi lại chúng không cho biết lần trước đã ghi chưa.
 * - **Không bao giờ chắc chắn, phải giữ khóa:** `offline`, mọi 5xx kể cả 503, 401, `session_changed`, `idempotency_conflict`
 *   và mọi mã khác, gồm cả mã mới mà bản app này chưa biết.
 */
export function isRefused(pending: Pending, err: unknown, first: boolean): boolean {
  if (!(err instanceof ApiError) || err.status < 400 || err.status >= 500) return false;
  if (refusals[pending.operation].includes(err.code)) return true;
  if (err.code === "invalid_request") return first || err.field !== undefined;
  return first && (err.code === "forbidden" || err.code === "payload_too_large");
}
