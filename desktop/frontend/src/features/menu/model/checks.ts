import { formatMoney, parseMoney } from "@/shared/format/money";
import { textLength } from "@/shared/format/text";

/** Các hàm ở đây trả về câu báo lỗi hiện ngay dưới ô, rỗng khi ô đúng. */

/** `empty` là câu báo khi chưa nhập, như "Nhập tên món". */
export function checkName(text: string, empty: string): string {
  const n = textLength(text.trim());
  if (n === 0) return empty;
  return n > 100 ? "Tên dài tối đa 100 ký tự" : "";
}

export const checkDescription = (text: string): string => (textLength(text) > 500 ? "Mô tả dài tối đa 500 ký tự" : "");

/** Giá viết không có đ, như trong ô nhập. */
export const priceText = (price: number): string => formatMoney(price).replace("đ", "");

/** Chặn cả giá từ 1đ đến 999đ: gần như luôn là gõ thiếu ba số 0. 0đ thì hợp lệ. */
export function checkPrice(text: string): string {
  const price = parseMoney(text);
  if (!price.ok) return price.message;
  const { value } = price;
  if (value === 0 || value >= 1000) return "";
  return `Giá này là ${formatMoney(value)}. Nếu là ${value} nghìn, hãy nhập ${priceText(value * 1000)}`;
}

/** Đọc số nguyên từ 0 đến `limit`, null khi sai. */
export function parseCount(text: string, limit: number): number | null {
  const n = /^\d+$/.test(text.trim()) ? Number(text) : Number.NaN;
  return n <= limit ? n : null;
}

export const checkCount = (text: string, limit: number): string =>
  parseCount(text, limit) === null ? `Nhập số từ 0 đến ${limit}` : "";

/** Số tùy chọn nhiều nhất mà một nhóm cho chọn. */
export const maxSelect = 50;

/** Số tùy chọn ít nhất khách phải chọn. */
export function checkLeast(least: string, most: string): string {
  const [low, high] = [parseCount(least, maxSelect), parseCount(most, maxSelect)];
  if (low !== null && high !== null && low > high) return "Không được lớn hơn số nhiều nhất";
  return checkCount(least, maxSelect);
}
