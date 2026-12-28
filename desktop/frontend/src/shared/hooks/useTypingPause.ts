import { useCallback, useEffect, useRef } from "react";

/** Lâu hơn khoảng này không có phím nào thì coi như đã ngừng gõ. */
const pause = 1000;

const isField = (target: EventTarget | null) =>
  target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement;

/**
 * Cho hộp tự hiện mà người dùng không gọi. Trả về hàm `hold(box, next)`: đang gõ dở thì `box` giữ focus đến khi ngừng gõ
 * rồi mới đưa focus vào `next`, và trả về true; không gõ thì trả về false và không làm gì. `box` không phải ô nhập, nên
 * các phím gõ nốt, kể cả qua bộ gõ tiếng Việt, không rơi vào đâu.
 */
export function useTypingPause() {
  const last = useRef(-Infinity);
  useEffect(() => {
    const listen = (event: KeyboardEvent) => {
      if (!isField(event.target)) return;
      // Enter trong ô một dòng là lưu: đã gõ xong.
      const done = event.key === "Enter" && !event.isComposing && event.target instanceof HTMLInputElement;
      last.current = done ? -Infinity : performance.now();
    };
    // Bấm chuột, như vào nút "Lưu", cũng là đã gõ xong.
    const stop = () => {
      last.current = -Infinity;
    };
    window.addEventListener("keydown", listen, true);
    window.addEventListener("pointerdown", stop, true);
    return () => {
      window.removeEventListener("keydown", listen, true);
      window.removeEventListener("pointerdown", stop, true);
    };
  }, []);

  return useCallback((box: HTMLElement, next: HTMLElement | null): boolean => {
    if (performance.now() - last.current > pause) return false;
    const waiting = new AbortController();
    const finish = () => {
      waiting.abort();
      // Người dùng đã tự bấm vào chỗ khác thì để yên.
      if (document.activeElement === box) next?.focus();
    };
    let timer = setTimeout(finish, pause);
    box.addEventListener(
      "keydown",
      (event) => {
        if (event.target !== box) return;
        // Tab đưa các phím sau vào một ô của hộp.
        if (event.key === "Tab") event.preventDefault();
        clearTimeout(timer);
        timer = setTimeout(finish, pause);
      },
      { signal: waiting.signal },
    );
    box.focus();
    return true;
  }, []);
}
