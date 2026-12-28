import { EyeIcon } from "@phosphor-icons/react/dist/csr/Eye";
import { EyeSlashIcon } from "@phosphor-icons/react/dist/csr/EyeSlash";
import { useState } from "react";
import { IconButton } from "./IconButton";
import { inputLook } from "./controlLook";
import { Field } from "./Field";
import type { InputProps } from "./Input";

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
