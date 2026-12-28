import { type ReactNode, useId } from "react";

interface OptionGroupProps {
  title: string;
  /** Được chọn bao nhiêu. */
  rule: string;
  /** Lỗi của nhóm, thay cho `rule`. */
  error?: string;
  children: ReactNode;
}

/** Các lựa chọn của một nhóm, xếp hai cột. */
export function OptionGroup({ title, rule, error, children }: OptionGroupProps) {
  const id = useId();
  return (
    <div role="group" aria-labelledby={id} className="flex w-full flex-col gap-8">
      <div className="flex flex-wrap items-baseline justify-between gap-x-12">
        <h3 id={id} className="min-w-0 font-semibold wrap-anywhere">
          {title}
        </h3>
        <p className={`text-small ${error ? "text-danger" : "text-muted"}`}>{error || rule}</p>
      </div>
      <div className="grid grid-cols-2 gap-8">{children}</div>
    </div>
  );
}
