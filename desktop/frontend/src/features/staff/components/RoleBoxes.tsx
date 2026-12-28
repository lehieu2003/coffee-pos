import { useId } from "react";
import { Checkbox } from "@/shared/ui/Checkbox";
import type { Form } from "@/shared/hooks/useForm";
import { type Role, roles } from "../model/roles";

interface RoleBoxesProps {
  chosen: Role[];
  onChange: (role: Role, on: boolean) => void;
  form: Form;
  busy: boolean;
}

/** Các ô đánh dấu vai trò, mỗi ô kèm một câu nói vai trò đó làm được gì. */
export function RoleBoxes({ chosen, onChange, form, busy }: RoleBoxesProps) {
  const id = useId();
  const error = form.error("roles");
  return (
    // oxlint-disable-next-line jsx-a11y/no-noninteractive-element-interactions -- Focus nổi lên từ các ô, để cuộn cả lời báo vào tầm nhìn.
    <div
      role="group"
      aria-labelledby={id}
      className="flex flex-col gap-8"
      onFocus={(event) => error && event.currentTarget.scrollIntoView({ block: "nearest" })}
    >
      <p id={id} className="font-medium">
        Vai trò
      </p>
      {/* Trên các ô, để cửa sổ thấp không che mất. */}
      {error && (
        <p id={`${id}-error`} className="text-small text-danger">
          {error}
        </p>
      )}
      {roles.map((role, i) => (
        <Checkbox
          key={role.id}
          label={role.name}
          description={role.does}
          checked={chosen.includes(role.id)}
          onChange={(on) => {
            onChange(role.id, on);
            form.setError("roles", "");
          }}
          disabled={busy}
          errorId={error ? `${id}-error` : undefined}
          ref={i === 0 ? form.control("roles") : undefined}
        />
      ))}
    </div>
  );
}
