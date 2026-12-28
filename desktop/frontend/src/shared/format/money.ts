/** Giá lớn nhất mà hợp đồng API nhận. */
export const maxMoney = 100_000_000;

/** Viết số tiền dạng 35.000đ. */
export function formatMoney(n: number): string {
  const digits = Math.abs(n)
    .toString()
    .replace(/\B(?=(\d{3})+$)/g, ".");
  return `${n < 0 ? "-" : ""}${digits}đ`;
}

export type ParsedMoney = { ok: true; value: number } | { ok: false; message: string };

// Không nhận 000: đó là giá gõ dở, không phải 0đ.
const plain = /^(?:0|0*[1-9][0-9]*)$/;
// Chỉ nhận nhóm đủ ba chữ số và một loại dấu, để 35.5 không bị hiểu thành 355 hay 35.
const grouped = /^[1-9][0-9]{0,2}(?:(?:\.[0-9]{3})+|(?:,[0-9]{3})+|(?: [0-9]{3})+)$/;

/**
 * Đọc giá người dùng nhập, như 35000, 35.000, 35,000, 35 000, 35k, 35.000đ hoặc 35.000 VND. Cách viết không rõ là bao
 * nhiêu, như 35.5 hay 35.000,00, là lỗi. `message` hiện được ngay dưới ô.
 */
export function parseMoney(input: string): ParsedMoney {
  const text = input
    // Các dấu cách không ngắt mà bàn phím và bảng tính hay chèn vào số.
    .replace(/[\u00a0\u202f\u2009]/g, " ")
    .trim()
    .replace(/\s*(?:đ|₫|vnd|vnđ)$/iu, "")
    // Có dấu phân nhóm thì không nhận chữ k, vì 3.5k và 35.000k không rõ là bao nhiêu.
    .replace(/^([1-9][0-9]*) ?k$/i, "$1000");
  if (!plain.test(text) && !grouped.test(text)) return { ok: false, message: "Nhập số tiền, như 35.000" };
  const value = Number(text.replace(/[., ]/g, ""));
  if (value > maxMoney) return { ok: false, message: `Giá phải từ 0 đến ${formatMoney(maxMoney)}` };
  return { ok: true, value };
}
