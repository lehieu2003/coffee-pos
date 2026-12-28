import { useRef, useState } from "react";
import { Password } from "@/shared/ui/Field";
import { FormFrame } from "@/shared/ui/FormFrame";
import { toast } from "@/shared/ui/Toasts";
import { api, ApiError, isUnclear, ok } from "@/platform/api";
import { currentProblem, passwordProblem, passwordRule } from "../model/checks";
import { type StaffFormProps, useRequest, useStaffForm } from "./useStaffForm";

interface ChangePasswordFormProps extends StaffFormProps {
  /** Quay lại khung sửa; hỏi về nội dung chưa lưu trước. */
  onBack: () => void;
  /** Đã xong: về khung sửa mà không hỏi. */
  onChanged: () => void;
}

/** Form đổi mật khẩu của chính mình: đặt lại sẽ làm mất cả phiên đang dùng. */
export function ChangePasswordForm({ onBack, onChanged, ...props }: ChangePasswordFormProps) {
  const [current, setCurrent] = useState("");
  const [password, setPassword] = useState("");
  const { form, busy, failure, clearFailure, report } = useStaffForm(
    props.savingKey,
    (current !== "" || password !== "") && "Bỏ mật khẩu đang đổi?",
  );
  const saving = useRequest(props, () =>
    ok(api.POST("/v1/me/password", { body: { current_password: current, new_password: password } })),
  );
  /** Đã có lần gửi không rõ kết quả, nên mật khẩu có thể đã đổi. */
  const uncertain = useRef(false);

  const submit = () => {
    clearFailure();
    const fine = form.check([
      ["current_password", currentProblem(current)],
      ["new_password", passwordProblem(password)],
    ]);
    if (!fine) return;
    saving.run(undefined, {
      onSuccess: () => {
        toast("Đã đổi mật khẩu");
        onChanged();
      },
      onError: (err) => {
        if (isUnclear(err)) uncertain.current = true;
        const changed = err instanceof ApiError && err.code === "invalid_credentials" && uncertain.current;
        const said = changed
          ? new ApiError(
              err.code,
              `${err.message}. Có thể lần trước đã đổi xong và mật khẩu mới đã dùng được.`,
              err.status,
              err.field,
            )
          : err;
        report(
          said,
          "Có thể mật khẩu đã đổi. Nếu bấm lại mà báo sai mật khẩu hiện tại thì mật khẩu mới đã dùng được.",
          ["current_password", "new_password"],
        );
      },
    });
  };
  return (
    <FormFrame
      title="Đổi mật khẩu"
      busy={busy}
      saving={saving.pending}
      failure={failure}
      save="Đổi mật khẩu"
      savingLabel="Đang đổi…"
      saveRef={form.control("save")}
      back={{ label: "Quay lại", onClick: onBack }}
      onSubmit={submit}
      onClose={props.onLeave}
    >
      <p>Các máy khác đang dùng tài khoản này sẽ bị đăng xuất.</p>
      <Password
        label="Mật khẩu hiện tại"
        autoComplete="current-password"
        // oxlint-disable-next-line jsx-a11y/no-autofocus -- Khung vừa mở để nhập.
        autoFocus
        {...form.input("current_password", current, setCurrent, currentProblem)}
      />
      <Password
        label="Mật khẩu mới"
        hint={passwordRule}
        autoComplete="new-password"
        {...form.input("new_password", password, setPassword, passwordProblem)}
      />
    </FormFrame>
  );
}
