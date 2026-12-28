import { useEffect, useEffectEvent } from "react";

const isTyping = (target: EventTarget | null) =>
  target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement;

/** Phím `/` vào ô tìm, `F9` mở thu tiền. Không chạy khi hộp thoại đang mở, và phím đang giữ chỉ tính một lần. */
export function useShortcuts({ onSearch, onCollect }: { onSearch: () => void; onCollect: () => void }): void {
  const press = useEffectEvent((event: KeyboardEvent) => {
    if (event.repeat || event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey) return;
    if (document.querySelector("[data-dialog]")) return;
    if (event.key === "F9") onCollect();
    else if (event.key === "/" && !isTyping(event.target)) onSearch();
    else return;
    // Dấu / không được gõ vào ô vừa nhận focus.
    event.preventDefault();
  });
  useEffect(() => {
    const listen = (event: KeyboardEvent) => press(event);
    document.addEventListener("keydown", listen);
    return () => document.removeEventListener("keydown", listen);
  }, []);
}
