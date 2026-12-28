import { useState } from "react";
import { Password } from "@/shared/ui/Field";
import { FormFrame } from "@/shared/ui/FormFrame";
import { toast } from "@/shared/ui/Toasts";
import { api, ok } from "@/platform/api";
import { passwordProblem, passwordRule } from "../model/checks";
import { named, type Staff } from "../model/staff";
import { type StaffFormProps, useRequest, useStaffForm } from "./useStaffForm";

interface PasswordFormProps extends StaffFormProps {
  person: Staff;
  /** Quay lại khung sửa; hỏi về nội dung chưa lưu trước. */
  onBack: () => void;
  /** Đã xong: về khung sửa mà không hỏi. */
  onChanged: () => void;
}

/** Form đặt mật khẩu mới cho người khác. */
export function ResetPasswordForm({ person, onBack, onChanged, ...props }: PasswordFormProps) {
  const [password, setPassword] = useState("");
  const { form, busy, failure, clearFailure, report } = useStaffForm(
    props.savingKey,
    password !== "" && `Bỏ mật khẩu đang đặt cho ${named(person)}?`,
  );
  const saving = useRequest(props, () =>
    ok(api.POST("/v1/staff/{id}/password", { params: { path: { id: person.id } }, body: { password } })),
  );
  const submit = () => {
    clearFailure();
    if (!form.check([["password", passwordProblem(password)]])) return;
    saving.run(undefined, {
      onSuccess: () => {
        toast(`Đã đặt lại mật khẩu của ${person.display_name}`, {
          description: person.active ? undefined : "Tài khoản vẫn khóa.",
        });
        onChanged();
      },
      onError: (err) =>
        report(err, "Chưa rõ đã đặt lại hay chưa. Bấm Đặt lại mật khẩu lần nữa với đúng mật khẩu này.", ["password"]),
    });
  };
  return (
    <FormFrame
      title="Đặt lại mật khẩu"
      busy={busy}
      saving={saving.pending}
      failure={failure}
      save="Đặt lại mật khẩu"
      savingLabel="Đang đặt lại…"
      saveRef={form.control("save")}
      back={{ label: "Quay lại", onClick: onBack }}
      onSubmit={submit}
      onClose={props.onLeave}
    >
      <p className="wrap-break-word">
        {person.active
          ? `${named(person)} sẽ bị đăng xuất trên mọi máy và phải nhận mật khẩu mới từ bạn.`
          : `${named(person)} đang bị khóa. Đặt lại mật khẩu xong tài khoản vẫn khóa, và phải mở khóa thì mới đăng nhập được.`}
      </p>
      <Password
        label="Mật khẩu mới"
        hint={passwordRule}
        autoComplete="new-password"
        // oxlint-disable-next-line jsx-a11y/no-autofocus -- Khung vừa mở để nhập.
        autoFocus
        {...form.input("password", password, setPassword, passwordProblem)}
      />
    </FormFrame>
  );
}
