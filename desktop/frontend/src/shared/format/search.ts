/** Đưa chữ về dạng để so khi tìm và xếp thứ tự: không dấu, chữ thường. */
export function fold(text: string): string {
  return text
    .normalize("NFD")
    .replace(/\p{Mn}/gu, "")
    .replace(/[đĐ]/g, "d")
    .toLowerCase();
}

/** Cho biết `text` có đủ mọi từ của `query` không, bỏ qua dấu và thứ tự từ. `query` trống thì luôn khớp. */
export function matches(text: string, query: string): boolean {
  const folded = fold(text);
  return fold(query)
    .split(/\s+/)
    .every((word) => folded.includes(word));
}
