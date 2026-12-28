import { EyeIcon } from "@phosphor-icons/react/dist/csr/Eye";
import { EyeSlashIcon } from "@phosphor-icons/react/dist/csr/EyeSlash";
import { type ComponentProps, type ReactNode, useId, useState } from "react";
import { IconButton } from "./Button";

/** Thuộc tính mà `Field` đưa cho ô bên trong, để nhãn và lỗi gắn với nó. */
export interface ControlProps {
  id: string;
  "aria-invalid": boolean;
  "aria-describedby": string | undefined;
}

interface FieldProps {
  label: string;
  /** Quy tắc của ô, luôn hiện ngay dưới ô. */
  hint?: string;
  /** Lỗi hiện ngay dưới ô và nói cách sửa; rỗng hoặc không nêu thì không có lỗi. */
  error?: string;
  children: (control: ControlProps) => ReactNode;
}

export const controlLook =
  "min-h-44 w-full min-w-0 rounded-control border border-field bg-surface px-12 transition-colors placeholder:text-muted hover:border-ink focus:border-accent focus:outline-2 focus:outline-accent aria-invalid:border-danger disabled:opacity-50";

/** Riêng ô nhập: ô chọn là nút, mà mọi nút đều khớp `:read-only`. */
const inputLook = `${controlLook} read-only:text-muted`;

/** Một ô có nhãn ở trên và lỗi ngay dưới. Ô nhận focus thì cả nhãn và lỗi được cuộn vào chỗ nhìn thấy. */
export function Field({ label, hint, error, children }: FieldProps) {
  const id = useId();
  const described = [hint && `${id}-hint`, error && `${id}-error`].filter(Boolean).join(" ");
  return (
    <div
      className="flex w-full min-w-0 flex-col gap-8"
      onFocus={(event) => event.currentTarget.scrollIntoView({ block: "nearest" })}
    >
      <label htmlFor={id}>{label}</label>
      {children({ id, "aria-invalid": Boolean(error), "aria-describedby": described || undefined })}
      {hint && (
        <p id={`${id}-hint`} className="text-small text-muted">
          {hint}
        </p>
      )}
      {error && (
        <p id={`${id}-error`} className="text-small text-danger">
          {error}
        </p>
      )}
    </div>
  );
}

type InputProps = Omit<ComponentProps<"input">, "id" | "value" | "onChange" | "className"> & {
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

/** Ô mật khẩu có nút hiện và ẩn. */
export function Password({ label, hint, error, value, onChange, ...rest }: Omit<InputProps, "type" | "numeric">) {
  const [shown, setShown] = useState(false);
  return (
    <Field label={label} hint={hint} error={error}>
      {(control) => (
        <div className="flex gap-8">
          <input
            autoCapitalize="none"
            autoCorrect="off"
            spellCheck={false}
            {...rest}
            {...control}
            type={shown ? "text" : "password"}
            value={value}
            onChange={(event) => onChange(event.target.value)}
            className={inputLook}
          />
          <IconButton
            label={shown ? "Ẩn mật khẩu" : "Hiện mật khẩu"}
            icon={shown ? EyeSlashIcon : EyeIcon}
            onClick={() => setShown(!shown)}
          />
        </div>
      )}
    </Field>
  );
}

/** Ô tìm trên danh sách. Esc xóa chữ trong ô; ô trống thì Esc làm việc khác, như đóng khung chi tiết. */
export function Search({ onKeyDown, ...props }: InputProps) {
  return (
    <Input
      role="searchbox"
      enterKeyHint="search"
      {...props}
      onKeyDown={(event) => {
        if (event.key === "Escape" && props.value !== "") {
          event.preventDefault();
          props.onChange("");
        }
        onKeyDown?.(event);
      }}
    />
  );
}
