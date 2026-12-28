import { MinusIcon } from "@phosphor-icons/react/dist/csr/Minus";
import { PlusIcon } from "@phosphor-icons/react/dist/csr/Plus";
import type { Ref } from "react";
import { IconButton } from "@/shared/ui/IconButton";
import { inputLook } from "@/shared/ui/controlLook";
import { Field } from "@/shared/ui/Field";
import { checkQuantity, maxQuantity } from "../model/choice";

interface QuantityFieldProps {
  value: string;
  onChange: (value: string) => void;
  error: string;
  ref?: Ref<HTMLInputElement>;
}

/** Ô số lượng của khung chọn món, có nút tăng giảm hai bên. */
export function QuantityField({ value, onChange, error, ref }: QuantityFieldProps) {
  // Ô đang gõ dở thì hai nút bắt đầu lại từ 1.
  const now = checkQuantity(value) === "" ? Number(value) : 0;
  return (
    <Field label="Số lượng" error={error}>
      {(control) => (
        <div className="flex items-center gap-8">
          <IconButton
            icon={MinusIcon}
            label="Giảm số lượng"
            disabled={now === 1}
            onClick={() => onChange(String(Math.max(1, now - 1)))}
          />
          <input
            {...control}
            ref={ref}
            inputMode="numeric"
            autoComplete="off"
            value={value}
            onChange={(event) => onChange(event.target.value)}
            onFocus={(event) => event.target.select()}
            className={`${inputLook} digits text-center`}
          />
          <IconButton
            icon={PlusIcon}
            label="Tăng số lượng"
            disabled={now === maxQuantity}
            onClick={() => onChange(String(now + 1))}
          />
        </div>
      )}
    </Field>
  );
}
