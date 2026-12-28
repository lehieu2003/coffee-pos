const arrows = ["ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight"];

/**
 * Ghi vào `<html data-keyboard>` khi người dùng đang đi lại bằng bàn phím, đến khi chuột hay ngón tay bấm. Trình duyệt coi
 * gõ mật khẩu cũng là dùng bàn phím, nên `:focus-visible` một mình vẽ viền quanh cả màn cho người chỉ vừa đăng nhập.
 */
export function watchKeyboard(): void {
  const root = document.documentElement;
  document.addEventListener(
    "keydown",
    ({ key, target }) => {
      const typing = target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement;
      if (key === "Tab" || (arrows.includes(key) && !typing)) root.dataset.keyboard = "";
    },
    true,
  );
  document.addEventListener("pointerdown", () => delete root.dataset.keyboard, true);
}
