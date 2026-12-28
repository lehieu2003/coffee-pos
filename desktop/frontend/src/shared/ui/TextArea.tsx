import type { ComponentProps } from "react";
import { inputLook } from "./controlLook";
import { Field } from "./Field";

type TextAreaProps = Omit<ComponentProps<"textarea">, "id" | "value" | "onChange" | "className"> & {
  label: string;
  hint?: string;
  error?: string;
  value: string;
  onChange: (value: string) => void;
};

/** Ô nhập nhiều dòng; Enter là xuống dòng. `rows` là số dòng nhìn thấy, mặc định 3; dài hơn thì cuộn trong ô. */
export function TextArea({ label, hint, error, value, onChange, ...rest }: TextAreaProps) {
  return (
    <Field label={label} hint={hint} error={error}>
      {(control) => (
        <textarea
          rows={3}
          spellCheck={false}
          {...rest}
          {...control}
          value={value}
          onChange={(event) => onChange(event.target.value)}
          className={`${inputLook} resize-none py-8`}
        />
      )}
    </Field>
  );
}
