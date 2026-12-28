/** Đưa focus vào ô đầu tiên của khung chi tiết đang mở. */
export function enterDetail(): void {
  document.querySelector<HTMLElement>("[data-detail] input")?.focus();
}
