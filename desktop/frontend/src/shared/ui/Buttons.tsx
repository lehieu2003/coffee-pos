import type { ReactNode } from "react";

/** Hàng nút cuối khung chi tiết: nút hủy bên trái, nút chính bên phải. */
export function Buttons({ children }: { children: ReactNode }) {
  return <div className="flex w-full flex-wrap justify-end gap-12">{children}</div>;
}
