import type { ReactNode } from "react";

/** Nội dung của tab đang mở. */
export function TabPanel({ tab, children }: { tab: string; children: ReactNode }) {
  return (
    <div
      role="tabpanel"
      aria-labelledby={`tab-${tab}`}
      className="flex min-h-0 w-full grow flex-col gap-16 @max-split:shrink-0"
    >
      {children}
    </div>
  );
}
