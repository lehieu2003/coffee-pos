import type { KeyboardEvent, MouseEvent } from "react";

/**
 * Bỏ qua Enter và phím cách đang được giữ. Việc của phím vừa bấm có thể đưa focus sang nút, và phím còn giữ thì không
 * được làm luôn việc của nút đó. Nút ở đây đã có sẵn; ô một dòng mà Enter là "Lưu" và hàng bấm được thì tự gắn.
 */
export function ignoreHeld(event: KeyboardEvent): void {
  if (event.repeat && (event.key === "Enter" || event.key === " ")) event.preventDefault();
}

/**
 * WebKit trên macOS không đưa focus vào nút khi bấm chuột, nên hộp thoại đóng lại không biết trả focus về đâu. Enter
 * trong ô nhập cũng bấm nút gửi, với detail là 0, và khi đó con trỏ phải ở lại ô. Nút ở đây đã có sẵn; `<button>` tự
 * viết thì tự gọi.
 */
export function takeFocus(event: MouseEvent<HTMLButtonElement>): void {
  if (event.detail > 0) event.currentTarget.focus();
}
