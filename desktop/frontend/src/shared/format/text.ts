/** Số ký tự như server đếm: chữ có dấu là một ký tự, dù bàn phím gõ nó thành mấy phần. */
export const textLength = (text: string): number => [...text.normalize("NFC")].length;
