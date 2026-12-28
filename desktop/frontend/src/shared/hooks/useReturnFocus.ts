import { useEffect, useReducer, useRef } from "react";

/**
 * Đưa bàn phím về danh sách sau khi khung chi tiết đóng. Gọi hàm trả về lúc đóng, với nơi cần về. `ready` là false khi
 * danh sách chưa hiện kết quả vừa lưu; `focus` chạy sau lần dựng đầu tiên mà nó là true.
 */
export function useReturnFocus<T>(ready: () => boolean, focus: (target: T) => void) {
  const returning = useRef<{ target: T } | null>(null);
  const [, render] = useReducer((n: number) => n + 1, 0);
  useEffect(() => {
    if (!returning.current || !ready()) return;
    const { target } = returning.current;
    returning.current = null;
    focus(target);
  });
  return (target: T) => {
    returning.current = { target };
    render();
  };
}
