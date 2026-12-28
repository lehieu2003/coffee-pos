import { textLength } from "@/shared/format/text";

/** Các hàm ở đây trả về câu báo lỗi dưới ô, rỗng khi ô đúng. */

export function reasonProblem(text: string): string {
  const length = textLength(text.trim());
  if (length === 0) return "Nhập lý do";
  return length > 200 ? "Lý do dài tối đa 200 ký tự" : "";
}

/** Có bắt buộc ghi chú hay không là do server quyết định, nên ô trống không phải lỗi ở đây. */
export const closeNoteProblem = (text: string): string =>
  textLength(text.trim()) > 500 ? "Ghi chú dài tối đa 500 ký tự" : "";
