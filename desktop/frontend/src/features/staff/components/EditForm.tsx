import { KeyIcon } from "@phosphor-icons/react/dist/csr/Key";
import { useState } from "react";
import { Secondary } from "@/shared/ui/Button";
import { Confirm } from "@/shared/ui/Confirm";
import { Input } from "@/shared/ui/Field";
import { FormFrame } from "@/shared/ui/FormFrame";
import { toast } from "@/shared/ui/Toasts";
import { roleNames } from "../model/roles";
import { refreshSession, useSession } from "@/platform/session";
import { nameProblem } from "../model/checks";
import { Lock } from "./Lock";
import { RoleBoxes } from "./RoleBoxes";
import { applyEdits, sameRoles, type Staff } from "../model/staff";
import { updateStaff } from "../api/updateStaff";
import { useDraft } from "./useDraft";
import { type StaffFormProps, useRequest, useStaffForm } from "./useStaffForm";

interface EditFormProps extends StaffFormProps {
  /** Dữ liệu mới nhất đã biết của người đang sửa. */
  person: Staff;
  /** Mở khung mật khẩu; `self` là của chính người đang dùng. */
  onPassword: (self: boolean) => void;
  onLocked: (person: Staff) => void;
}

/** Form sửa một nhân viên, kèm mật khẩu và khóa tài khoản. */
export function EditForm({ person, onPassword, onLocked, ...props }: EditFormProps) {
  const { data, savingKey, onLeave, onDone, onSaved } = props;
  const self = useSession().staff?.id === person.id;
  const { name, setName, chosen, setRole, body, edits, dirty } = useDraft(person);
  const { form, busy, failure, clearFailure, report } = useStaffForm(
    savingKey,
    dirty && `Bỏ thay đổi của ${person.display_name}?`,
  );
  const saving = useRequest(props, () => updateStaff(person.id, body, edits));
  const [demoting, setDemoting] = useState(false);

  /** Vai trò lúc mở khung, sau lần đọc lại đi kèm, để biết người khác có đổi trong lúc sửa không. */
  const [opened, setOpened] = useState({ roles: person.roles, step: data.step, reread: false });
  if (!opened.reread && opened.step !== data.step) setOpened({ roles: person.roles, step: data.step, reread: true });

  const send = () => {
    clearFailure();
    saving.run(undefined, {
      onSuccess: (saved) => {
        const changed = !sameRoles(saved.roles, applyEdits(edits, opened.roles));
        toast(`Đã lưu ${saved.display_name}`, {
          description: changed ? `Vai trò vừa được người khác đổi, nay là ${roleNames(saved.roles)}` : undefined,
        });
        setDemoting(false);
        onDone();
        onSaved(saved);
        // Tên ở thanh bên và các màn được dùng theo phiên. Bỏ vai trò quản lý thì màn này đóng ngay.
        if (self) void refreshSession();
      },
      onError: (err) => {
        const unclear = "Chưa rõ đã lưu hay chưa. Hãy xem lại danh sách rồi thử lại.";
        if (report(err, unclear, ["display_name", "roles"])) setDemoting(false);
      },
    });
  };
  const submit = () => {
    clearFailure();
    const fine = form.check([
      ["display_name", nameProblem(name)],
      ["roles", chosen.length === 0 ? "Chọn ít nhất một vai trò" : ""],
    ]);
    if (!fine) return;
    if (!dirty) onDone();
    else if (self && edits.remove.includes("manager")) setDemoting(true);
    else send();
  };

  return (
    <>
      <FormFrame
        title={self ? "Tài khoản của bạn" : "Sửa nhân viên"}
        busy={busy}
        saving={saving.pending}
        failure={failure}
        saveRef={form.control("save")}
        onSubmit={submit}
        onClose={onLeave}
      >
        <Input label="Tên hiển thị" {...form.input("display_name", name, setName, nameProblem)} />
        <div className="flex flex-col gap-4">
          <p className="text-small text-muted">Tên đăng nhập</p>
          <p className="wrap-break-word">{person.username}</p>
        </div>
        <RoleBoxes chosen={chosen} onChange={setRole} form={form} busy={busy} />
        <div className="flex flex-col items-start gap-12 border-t border-line pt-16">
          <Secondary
            label={self ? "Đổi mật khẩu" : "Đặt lại mật khẩu"}
            icon={KeyIcon}
            disabled={busy}
            onClick={() => onPassword(self)}
          />
          <Lock {...props} person={person} self={self} busy={busy} onLocked={onLocked} />
        </div>
      </FormFrame>
      <Confirm
        open={demoting}
        title="Bỏ vai trò quản lý của chính bạn?"
        message="Màn Nhân viên sẽ đóng ngay và bạn không tự lấy lại được vai trò này. Chỉ một quản lý khác mới cấp lại được."
        action="Bỏ vai trò quản lý"
        busy={saving.pending}
        busyLabel="Đang lưu…"
        dangerous
        failure={failure}
        onConfirm={send}
        onCancel={() => setDemoting(false)}
      />
    </>
  );
}
