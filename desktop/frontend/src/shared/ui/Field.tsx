import { type ReactNode, useId } from "react";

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
