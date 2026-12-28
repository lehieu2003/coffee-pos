import { type ReactNode, useRef } from "react";
import { ignoreHeld, takeFocus } from "./Button";

interface TabsProps {
  label: string;
  tabs: { id: string; label: string }[];
  value: string;
  /** Người dùng muốn mở tab khác. Màn hình đổi `value`, hoặc hỏi về nội dung chưa lưu trước. */
  onChange: (id: string) => void;
}

/** Các phần của một màn hình. Mũi tên trái phải đi giữa các tab, Enter hoặc phím cách mở. Nội dung nằm trong `TabPanel`. */
export function Tabs({ label, tabs, value, onChange }: TabsProps) {
  const buttons = useRef(new Map<string, HTMLButtonElement>());
  return (
    <div role="tablist" aria-label={label} className="flex shrink-0 gap-8 border-b border-line">
      {tabs.map((tab, index) => (
        <button
          key={tab.id}
          ref={(element) => {
            if (element) buttons.current.set(tab.id, element);
            else buttons.current.delete(tab.id);
          }}
          type="button"
          role="tab"
          id={`tab-${tab.id}`}
          aria-selected={tab.id === value}
          tabIndex={tab.id === value ? 0 : -1}
          onKeyDown={(event) => {
            ignoreHeld(event);
            const step = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
            const next = tabs[(index + step + tabs.length) % tabs.length];
            if (step !== 0 && next) buttons.current.get(next.id)?.focus();
          }}
          onClick={(event) => {
            takeFocus(event);
            if (tab.id !== value) onChange(tab.id);
          }}
          className="-mb-px min-h-44 border-b-2 border-transparent px-16 font-medium text-muted transition-colors hover:text-ink active:bg-surface-pressed aria-selected:border-accent aria-selected:text-accent"
        >
          {tab.label}
        </button>
      ))}
    </div>
  );
}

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
