export const controlLook =
  "min-h-44 w-full min-w-0 rounded-control border border-field bg-surface px-12 transition-colors placeholder:text-muted hover:border-ink focus:border-accent focus:outline-2 focus:outline-accent aria-invalid:border-danger disabled:opacity-50";

/** Riêng ô nhập: ô chọn là nút, mà mọi nút đều khớp `:read-only`. */
export const inputLook = `${controlLook} read-only:text-muted`;
