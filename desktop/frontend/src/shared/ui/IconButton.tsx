import type { Icon } from "@phosphor-icons/react/dist/lib/types";
import type { Ref } from "react";
import { ignoreHeld, takeFocus } from "./press";
import { Glyph } from "./Glyph";

interface IconButtonProps {
  label: string;
  icon: Icon;
  onClick: () => void;
  disabled?: boolean;
  ref?: Ref<HTMLButtonElement>;
}

/** Nút chỉ có biểu tượng; `label` dành cho trình đọc màn hình và chú thích khi rê chuột. */
export function IconButton({ label, icon, onClick, disabled, ref }: IconButtonProps) {
  return (
    <button
      ref={ref}
      type="button"
      aria-label={label}
      title={label}
      disabled={disabled}
      onKeyDown={ignoreHeld}
      onClick={(event) => {
        takeFocus(event);
        onClick();
      }}
      className="flex size-44 shrink-0 items-center justify-center rounded-control transition-colors hover:bg-surface-hover active:bg-surface-pressed disabled:opacity-50"
    >
      <Glyph icon={icon} />
    </button>
  );
}
