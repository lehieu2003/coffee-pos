import type { ComponentProps } from "react";
import { inputLook } from "./controlLook";
import { Field } from "./Field";

export type InputProps = Omit<ComponentProps<"input">, "id" | "value" | "onChange" | "className"> & {
  label: string;
  hint?: string;
  error?: string;
  /** Ô tiền và số: chữ số cùng độ rộng, căn phải như cột số. */
  numeric?: boolean;
  value: string;
  onChange: (value: string) => void;
};

/** Ô nhập một dòng. */
export function Input({ label, hint, error, numeric, value, onChange, ...rest }: InputProps) {
  return (
    <Field label={label} hint={hint} error={error}>
      {(control) => (
        <input
          autoCapitalize="none"
          autoCorrect="off"
          spellCheck={false}
          {...rest}
          {...control}
          value={value}
          onChange={(event) => onChange(event.target.value)}
          className={`${inputLook} ${numeric ? "digits text-right" : ""}`}
        />
      )}
    </Field>
  );
}
