import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { WifiSlashIcon } from "@phosphor-icons/react/dist/csr/WifiSlash";
import { type RefObject, useEffect, useRef, useState } from "react";
import type { LoginData } from "../api";
import { Primary } from "@/shared/ui/Button";
import { Notice } from "@/shared/ui/Notice";
import { Input } from "@/shared/ui/Input";
import { Password } from "@/shared/ui/Password";

interface Failure {
  message: string;
  offline: boolean;
}

interface CredentialsProps {
  /** Tên điền sẵn. */
  username: string;
  passwordInput: RefObject<HTMLInputElement | null>;
  data: LoginData;
}

/** Hai ô và nút đăng nhập; app quá cũ thì là lời báo cần cập nhật. */
export function Credentials(props: CredentialsProps) {
  const { online, requiredVersion, login, setTyping } = props.data;
  const [username, setUsername] = useState(props.username);
  const [password, setPassword] = useState("");
  const [errors, setErrors] = useState({ username: "", password: "" });
  const [failure, setFailure] = useState<Failure | null>(null);
  const [wasOnline, setWasOnline] = useState(online);
  const [busy, setBusy] = useState(false);
  const usernameInput = useRef<HTMLInputElement>(null);
  const { passwordInput } = props;

  // Phiên đã lưu không được mở đè lên người đang gõ. Go chạy các lời gọi song song, nên phải chờ lần trước xong.
  const typing = username !== "" || password !== "";
  const telling = useRef<Promise<unknown>>(Promise.resolve());
  const told = useRef(false);
  useEffect(() => {
    if (typing === told.current) return;
    told.current = typing;
    telling.current = telling.current.then(() => setTyping(typing)).catch(() => {});
  }, [typing, setTyping]);
  useEffect(
    () => () => {
      if (told.current) void telling.current.then(() => setTyping(false)).catch(() => {});
      told.current = false;
    },
    [setTyping],
  );

  if (requiredVersion) {
    return (
      <>
        <Notice tone="warning" icon={WarningCircleIcon}>
          Cần cập nhật ứng dụng
        </Notice>
        <p>Hãy báo quản lý cài bản {requiredVersion} trở lên.</p>
      </>
    );
  }

  const submit = async () => {
    if (busy) return;
    const name = username.trim();
    if (name !== "" && password === "" && document.activeElement === usernameInput.current) {
      passwordInput.current?.focus();
      return;
    }
    setFailure(null);
    setErrors({ username: name ? "" : "Nhập tên đăng nhập", password: password ? "" : "Nhập mật khẩu" });
    if (!name || !password) {
      (name ? passwordInput : usernameInput).current?.focus();
      return;
    }
    setBusy(true);
    try {
      const problem = await login(name, password);
      if (!problem) return;
      if (problem.code === "invalid_credentials") {
        setFailure({ message: "Tên đăng nhập hoặc mật khẩu không đúng", offline: false });
        setPassword("");
        passwordInput.current?.focus();
        return;
      }
      setFailure({ message: problem.message, offline: problem.code === "offline" });
    } catch {
      setFailure({ message: "Ứng dụng đang gặp sự cố. Hãy thử lại.", offline: false });
    } finally {
      setBusy(false);
    }
  };

  // Có mạng lại thì câu báo lỗi mạng không còn đúng.
  if (online !== wasOnline) {
    setWasOnline(online);
    if (online && failure?.offline) setFailure(null);
  }

  return (
    <form
      noValidate
      className="flex flex-col gap-16"
      onSubmit={(event) => {
        event.preventDefault();
        void submit();
      }}
    >
      <Input
        ref={usernameInput}
        label="Tên đăng nhập"
        autoComplete="username"
        // Màn chỉ có một việc, nên gõ được ngay.
        // oxlint-disable-next-line jsx-a11y/no-autofocus
        autoFocus={props.username === ""}
        readOnly={busy}
        error={errors.username}
        value={username}
        onChange={(value) => {
          setUsername(value);
          setErrors((e) => ({ ...e, username: "" }));
        }}
      />
      <Password
        ref={passwordInput}
        label="Mật khẩu"
        autoComplete="current-password"
        readOnly={busy}
        error={errors.password}
        value={password}
        onChange={(value) => {
          setPassword(value);
          setErrors((e) => ({ ...e, password: "" }));
        }}
      />
      <Primary label="Đăng nhập" busy={busy} busyLabel="Đang đăng nhập…" submit wide />
      {/* Giữ sẵn chỗ cho câu báo hai dòng, để form không nhảy. */}
      <div className="min-h-64">
        {failure ? (
          <Notice tone="danger" icon={WarningCircleIcon} alert>
            {failure.message}
          </Notice>
        ) : (
          !online && (
            <Notice tone="warning" icon={WifiSlashIcon}>
              Mất kết nối
            </Notice>
          )
        )}
      </div>
    </form>
  );
}
