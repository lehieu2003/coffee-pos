import type { ReactNode } from "react";

/** Đầu màn hình: tiêu đề bên trái, nút chính bên phải. */
export function Header({ title, action }: { title: string; action?: ReactNode }) {
  return (
    <header className="flex min-h-44 w-full shrink-0 items-center gap-16">
      <h1 className="min-w-0 grow text-title font-bold wrap-break-word">{title}</h1>
      {action}
    </header>
  );
}
