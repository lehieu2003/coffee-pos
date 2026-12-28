import { useRef, useState } from "react";
import { Input, Password } from "@/shared/ui/Field";
import { FormFrame } from "@/shared/ui/FormFrame";
import { toast } from "@/shared/ui/Toasts";
import { api, ApiError, isUnclear, ok, type Schemas } from "@/platform/api";
import type { Role } from "../model/roles";
import { cleanName, nameProblem, passwordProblem, passwordRule, usernameProblem, usernameRule } from "../model/checks";
import { RoleBoxes } from "./RoleBoxes";
import { applyEdits } from "../model/staff";
import { type StaffFormProps, useRequest, useStaffForm } from "./useStaffForm";

const takenByLostSave =
  "Tên đăng nhập này đã có, có thể từ lần lưu trước. Khi đó mật khẩu có hiệu lực là của lần lưu trước. Không chắc thì mở người đó trong danh sách rồi đặt lại mật khẩu.";

/** Form thêm nhân viên. */
export function CreateForm(props: StaffFormProps) {
  const { savingKey, onLeave, onDone, onSaved } = props;
  const [name, setName] = useState("");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [chosen, setChosen] = useState<Role[]>([]);
  const dirty = cleanName(name) !== "" || username.trim() !== "" || password !== "" || chosen.length > 0;
  const { form, busy, failure, clearFailure, report } = useStaffForm(savingKey, dirty && "Bỏ nhân viên đang nhập?");
  const saving = useRequest(props, (body: Schemas["StaffCreate"]) => ok(api.POST("/v1/staff", { body })));
  /** Các tên đăng nhập đã gửi mà không rõ kết quả, nên có thể server đã tạo. */
  const lost = useRef(new Set<string>());

  const submit = () => {
    clearFailure();
    const fine = form.check([
      ["display_name", nameProblem(name)],
      ["username", usernameProblem(username)],
      ["password", passwordProblem(password)],
      ["roles", chosen.length === 0 ? "Chọn ít nhất một vai trò" : ""],
    ]);
    if (!fine) return;
    const body = {
      display_name: cleanName(name),
      username: username.trim(),
      password,
      roles: applyEdits({ add: chosen, remove: [] }, []),
    };
    const key = body.username.toLowerCase();
    saving.run(body, {
      onSuccess: (person) => {
        toast(`Đã thêm ${person.display_name}`);
        onDone();
        onSaved(person);
      },
      onError: (err) => {
        const fields = ["display_name", "username", "password", "roles"];
        if (isUnclear(err)) lost.current.add(key);
        const taken = err instanceof ApiError && err.code === "duplicate_name" && lost.current.has(key);
        report(
          taken ? new ApiError(err.code, takenByLostSave, err.status, err.field) : err,
          "Chưa rõ đã lưu hay chưa. Hãy xem lại danh sách rồi thử lại.",
          fields,
        );
      },
    });
  };

  return (
    <FormFrame
      title="Thêm nhân viên"
      busy={busy}
      saving={saving.pending}
      failure={failure}
      saveRef={form.control("save")}
      onSubmit={submit}
      onClose={onLeave}
    >
      {/* oxlint-disable-next-line jsx-a11y/no-autofocus -- Khung vừa mở để nhập. */}
      <Input label="Tên hiển thị" autoFocus {...form.input("display_name", name, setName, nameProblem)} />
      <Input
        label="Tên đăng nhập"
        hint={usernameRule}
        {...form.input("username", username, setUsername, usernameProblem)}
      />
      <Password
        label="Mật khẩu"
        hint={passwordRule}
        autoComplete="new-password"
        {...form.input("password", password, setPassword, passwordProblem)}
      />
      <RoleBoxes
        chosen={chosen}
        onChange={(role, on) => setChosen((now) => (on ? [...now, role] : now.filter((r) => r !== role)))}
        form={form}
        busy={busy}
      />
    </FormFrame>
  );
}
