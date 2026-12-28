import { CaretDownIcon } from "@phosphor-icons/react/dist/csr/CaretDown";
import { CheckIcon } from "@phosphor-icons/react/dist/csr/Check";
import * as Base from "@radix-ui/react-select";
import type { Ref } from "react";
import { Glyph } from "./Glyph";
import { ignoreHeld } from "./press";
import { controlLook } from "./controlLook";
import { Field } from "./Field";

interface SelectProps<T> {
  label: string;
  error?: string;
  /** Giá trị đang chọn, null khi chưa chọn gì. */
  value: T | null;
  onChange: (value: T) => void;
  options: readonly T[];
  /** Chữ của một lựa chọn. */
  name: (option: T) => string;
  /** Hai giá trị có phải cùng một lựa chọn không; mặc định so bằng Object.is. */
  same?: (a: T, b: T) => boolean;
  /** Chữ hiện khi chưa chọn gì, như "Chọn danh mục". */
  placeholder?: string;
  disabled?: boolean;
  ref?: Ref<HTMLButtonElement>;
}

/** Ô chọn một trong nhiều giá trị, có nhãn ở trên và lỗi ngay dưới. */
export function Select<T>(props: SelectProps<T>) {
  const { label, error, value, onChange, options, name, same = Object.is, placeholder, disabled, ref } = props;
  const chosen = value === null ? -1 : options.findIndex((option) => same(option, value));
  return (
    <Field label={label} error={error}>
      {(control) => (
        <Base.Root
          value={chosen < 0 ? "" : String(chosen)}
          disabled={disabled}
          onValueChange={(index) => {
            const option = options[Number(index)];
            if (index !== "" && option !== undefined) onChange(option);
          }}
        >
          <Base.Trigger
            {...control}
            ref={ref}
            onKeyDown={ignoreHeld}
            className={`${controlLook} flex items-center justify-between gap-8 text-left`}
          >
            <span className="min-w-0 truncate">
              <Base.Value placeholder={placeholder} />
            </span>
            <Glyph icon={CaretDownIcon} />
          </Base.Trigger>
          <Base.Portal>
            <Base.Content
              position="popper"
              sideOffset={4}
              className="appear z-dialog max-h-(--radix-select-content-available-height) w-(--radix-select-trigger-width) overflow-hidden rounded-control border border-line bg-page shadow-float"
            >
              <Base.Viewport className="p-4">
                {options.map((option, index) => (
                  <Base.Item
                    // oxlint-disable-next-line react/no-array-index-key -- Giá trị của Radix là vị trí trong danh sách.
                    key={index}
                    value={String(index)}
                    className="flex min-h-44 items-center justify-between gap-12 rounded-control px-12 outline-none data-highlighted:bg-surface-hover data-[state=checked]:text-accent"
                  >
                    <Base.ItemText>{name(option)}</Base.ItemText>
                    <Base.ItemIndicator>
                      <Glyph icon={CheckIcon} />
                    </Base.ItemIndicator>
                  </Base.Item>
                ))}
              </Base.Viewport>
            </Base.Content>
          </Base.Portal>
        </Base.Root>
      )}
    </Field>
  );
}
