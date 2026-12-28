import { ChangePasswordForm } from "./ChangePasswordForm";
import { CreateForm } from "./CreateForm";
import { EditForm } from "./EditForm";
import { ResetPasswordForm } from "./ResetPasswordForm";
import type { Staff } from "../model/staff";
import type { StaffFormProps } from "./useStaffForm";

/** Việc mà khung chi tiết đang làm. `reset` là cho người khác, `change` là của chính mình. */
export type Subject = { kind: "create" } | { kind: "edit" | "reset" | "change"; person: Staff };

interface FormPanelProps extends StaffFormProps {
  panel: Subject & { key: number };
  open: (subject: Subject) => void;
  guard: (leave: () => void) => void;
  /** Mở khung sửa của một người. */
  onEdit: (id: string) => void;
  onLocked: (person: Staff) => void;
}

/** Form của việc đang mở. */
export function FormPanel({ panel, open, guard, onEdit, onLocked, ...common }: FormPanelProps) {
  if (panel.kind === "create") return <CreateForm key={panel.key} {...common} />;
  const { kind } = panel;
  // Người này có thể vừa được tải lại; không còn trong danh sách thì giữ bản đang có.
  const person = common.data.data?.find(({ id }) => id === panel.person.id) ?? panel.person;
  const back = () => onEdit(person.id);
  const password = { ...common, onBack: () => guard(back), onChanged: back };
  switch (kind) {
    case "edit":
      return (
        <EditForm
          key={panel.key}
          {...common}
          person={person}
          onPassword={(self) => guard(() => open({ kind: self ? "change" : "reset", person }))}
          onLocked={onLocked}
        />
      );
    case "reset":
      return <ResetPasswordForm key={panel.key} {...password} person={person} />;
    case "change":
      return <ChangePasswordForm key={panel.key} {...password} />;
  }
}
