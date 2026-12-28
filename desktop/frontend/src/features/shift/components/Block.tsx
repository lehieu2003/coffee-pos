import type { ReactNode } from "react";

/** Một nhóm nội dung có tiêu đề. */
export function Block({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="flex min-w-0 flex-col gap-8">
      <h2 className="text-heading font-semibold">{title}</h2>
      {children}
    </section>
  );
}
