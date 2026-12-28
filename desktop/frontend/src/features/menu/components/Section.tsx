import { type ReactNode, useId } from "react";

/** Một phần của form, có tiêu đề và cách phần trên bằng một đường kẻ. */
export function Section({ title, children }: { title: string; children: ReactNode }) {
  const id = useId();
  return (
    <div role="group" aria-labelledby={id} className="flex flex-col items-start gap-16 border-t border-line pt-16">
      <h3 id={id} className="text-heading font-semibold">
        {title}
      </h3>
      {children}
    </div>
  );
}
