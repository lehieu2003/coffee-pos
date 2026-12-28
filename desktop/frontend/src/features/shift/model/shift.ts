import type { Schemas } from "@/platform/api";
import { formatMoney } from "@/shared/format/money";
import { formatTime } from "@/shared/format/time";

export type Shift = Schemas["Shift"];
export type Movement = Schemas["CashMovement"];
export type MovementKind = Schemas["CashMovementKind"];

export const movementNames: Record<MovementKind, string> = { in: "Thu khác", out: "Chi khác" };

/** Chênh lệch bằng chữ, để không phải nhìn dấu hay màu mới hiểu. */
export function describeDifference(difference: number): {
  text: string;
  tone: "success" | "warning" | "danger";
} {
  if (difference === 0) return { text: "Khớp", tone: "success" };
  const amount = formatMoney(Math.abs(difference));
  return difference < 0 ? { text: `Thiếu ${amount}`, tone: "danger" } : { text: `Thừa ${amount}`, tone: "warning" };
}

export interface CountRow {
  id: string;
  /** Lần đếm thứ mấy, từ 1. */
  number: number;
  counted: number;
  by: string;
  at: string;
  /** Null khi server chưa trả số đáng có. */
  difference: number | null;
}

/**
 * Mọi lần đếm, cũ nhất trước. Hợp đồng chỉ trả chênh lệch của lần cuối, nên các lần trước tính từ số đáng có đã trả về:
 * nhờ vậy ai đếm bừa một số để dò rồi đếm lại cho khớp cũng để lại dấu vết.
 */
export function countRows({ counts, result }: Shift): CountRow[] {
  return counts.map(({ id, counted_cash, counted_by, counted_at }, index) => ({
    id,
    number: index + 1,
    counted: counted_cash,
    by: counted_by.display_name,
    at: counted_at,
    difference: result ? counted_cash - result.expected_cash : null,
  }));
}

/** Tổng các khoản thu khác hoặc chi khác. Chỉ hiện sau khi đã đếm, xem `Breakdown`. */
export const sumOf = ({ movements }: Shift, kind: MovementKind): number =>
  movements.filter((m) => m.kind === kind).reduce((sum, m) => sum + m.amount, 0);

/** Lúc và người mở ca. */
export const openedText = ({ opened_at, opened_by }: Shift): string =>
  `Mở lúc ${formatTime(opened_at)}, ${opened_by.display_name}`;

export const closedText = ({ closed_at, closed_by }: Shift): string =>
  closed_at && closed_by ? `Chốt lúc ${formatTime(closed_at)}, ${closed_by.display_name}` : "";

/** Tên gọi của một ca trong lịch sử. */
export const shiftTitle = ({ opened_at, opened_by }: Shift): string =>
  `Ca ${formatTime(opened_at)}, ${opened_by.display_name}`;
