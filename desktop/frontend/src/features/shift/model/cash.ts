import { formatMoney, maxMoney, parseMoney } from "@/shared/format/money";

/** Số tiền trong ô, hoặc null khi chưa đọc được. */
export function cashValue(text: string): number | null {
  const parsed = parseMoney(text);
  return parsed.ok ? parsed.value : null;
}

const plain = (amount: number): string => formatMoney(amount).replace("đ", "");

/** Viết lại số tiền dạng 500.000 khi rời ô; chưa đọc được thì để nguyên. */
export function tidyCash(text: string): string {
  const value = cashValue(text);
  return value === null ? text : plain(value);
}

/**
 * Câu báo dưới ô tiền, rỗng khi đúng. `least` là 1 khi 0đ không có nghĩa. Từ 1đ đến 999đ bị chặn như ô giá, vì gần như luôn
 * là gõ thiếu ba số 0.
 */
export function cashProblem(text: string, least: 0 | 1 = 0): string {
  const value = cashValue(text);
  if (value === null) return `Nhập số tiền từ 0đ đến ${formatMoney(maxMoney)}, như 500.000`;
  if (value < least) return "Số tiền phải lớn hơn 0đ";
  if (value === 0 || value >= 1000) return "";
  return `Số tiền này là ${formatMoney(value)}. Nếu là ${value} nghìn, hãy nhập ${plain(value * 1000)}`;
}
