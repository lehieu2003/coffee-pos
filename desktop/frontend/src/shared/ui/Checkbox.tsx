import { CheckIcon } from "@phosphor-icons/react/dist/csr/Check";
import { type Ref, useId } from "react";
import { Glyph } from "./Button";

interface CheckboxProps {
  label: string;
  /** Một câu nói lựa chọn này nghĩa là gì, hiện dưới nhãn. */
  description?: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
  disabled?: boolean;
  /** `id` của câu báo lỗi mà màn hình đặt ở trên nhóm ô; có nó thì ô được báo là sai. */
  errorId?: string;
  ref?: Ref<HTMLInputElement>;
}

/** Ô đánh dấu cho lựa chọn chờ bấm "Lưu". Việc có tác dụng ngay thì dùng `Switch`. Bấm vào chữ cũng được. */
export function Checkbox({ label, description, checked, onChange, disabled, errorId, ref }: CheckboxProps) {
  const id = useId();
  const described = [description && `${id}-description`, errorId].filter(Boolean).join(" ");
  return (
    <label className="relative flex min-h-44 w-full items-center gap-12">
      {/* Ô thật trong suốt và phủ cả hàng, nên cả hàng là vùng bấm và viền focus bao cả hàng. */}
      <input
        ref={ref}
        id={id}
        type="checkbox"
        checked={checked}
        onChange={(event) => onChange(event.target.checked)}
        disabled={disabled}
        aria-labelledby={`${id}-label`}
        aria-describedby={described || undefined}
        aria-invalid={Boolean(errorId)}
        className="peer absolute inset-0 size-full appearance-none rounded-control"
      />
      <span className="flex size-24 shrink-0 items-center justify-center rounded-control border border-field bg-surface text-on-accent transition-colors peer-checked:border-accent peer-checked:bg-accent peer-hover:border-ink peer-aria-invalid:border-danger peer-disabled:opacity-50">
        {checked && <Glyph icon={CheckIcon} />}
      </span>
      <span className="flex min-w-0 grow flex-col peer-disabled:opacity-50">
        <span id={`${id}-label`}>{label}</span>
        {description && (
          <span id={`${id}-description`} className="text-small text-muted">
            {description}
          </span>
        )}
      </span>
    </label>
  );
}
