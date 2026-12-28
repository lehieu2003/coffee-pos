import { SignOutIcon } from "@phosphor-icons/react/dist/csr/SignOut";
import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { WifiSlashIcon } from "@phosphor-icons/react/dist/csr/WifiSlash";
import { type RefObject, useEffect, useRef, useState } from "react";
import { Primary, Secondary, takeFocus } from "@/shared/ui/Button";
import { Dialog } from "@/shared/ui/Dialog";
import { Loading, Notice } from "@/shared/ui/Feedback";
import { Input, Password } from "@/shared/ui/Field";
import { Session } from "@/generated/mygo";
import { login, logout, setServer, useSession } from "@/platform/session";
import { useHasUnsaved } from "@/platform/unsaved";

/** Màn đăng nhập. */
export function Login() {
  const { starting, server_url } = useSession();
  const passwordInput = useRef<HTMLInputElement>(null);
  return (
    <main className="flex h-full justify-center overflow-y-auto bg-surface p-24">
      {starting ? (
        <Loading />
      ) : (
        <div className="my-auto flex w-card flex-col gap-16 rounded-card border border-line bg-page p-32">
          <h1 className="text-title font-bold">Coffee POS</h1>
          <Credentials username="" passwordInput={passwordInput} />
          <Server key={server_url} address={server_url} />
        </div>
      )}
    </main>
  );
}

/**
 * Hộp đăng nhập lại khi hết phiên, đè lên màn đang dở mà không đóng nó. Hộp không đóng được; người bị khóa, người khác
 * đến dùng máy và app quá cũ thì thoát bằng "Đăng xuất".
 */
export function Relogin() {
  const { needs_login, staff } = useSession();
  const unsaved = useHasUnsaved();
  const passwordInput = useRef<HTMLInputElement>(null);
  return (
    <Dialog open={needs_login && staff !== null} title="Phiên đăng nhập đã hết hạn" first={passwordInput} above>
      <Credentials username={staff?.username ?? ""} passwordInput={passwordInput} />
      {unsaved && <p>Đăng xuất sẽ bỏ nội dung chưa lưu.</p>}
      <Secondary label="Đăng xuất" icon={SignOutIcon} wide onClick={() => void logout()} />
    </Dialog>
  );
}

interface Failure {
  message: string;
  offline: boolean;
}

/** Hai ô và nút đăng nhập; app quá cũ thì là lời báo cần cập nhật. */
function Credentials(props: { username: string; passwordInput: RefObject<HTMLInputElement | null> }) {
  const { online, required_version } = useSession();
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
    telling.current = telling.current.then(() => Session.setTyping(typing)).catch(() => {});
  }, [typing]);
  useEffect(
    () => () => {
      if (told.current) void telling.current.then(() => Session.setTyping(false)).catch(() => {});
      told.current = false;
    },
    [],
  );

  if (required_version) {
    return (
      <>
        <Notice tone="warning" icon={WarningCircleIcon}>
          Cần cập nhật ứng dụng
        </Notice>
        <p>Hãy báo quản lý cài bản {required_version} trở lên.</p>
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

/** Mục sửa địa chỉ máy chủ, đóng sẵn vì chỉ dùng khi cài đặt. */
function Server({ address }: { address: string }) {
  const [open, setOpen] = useState(false);
  const [value, setValue] = useState(address);
  const [error, setError] = useState("");
  const save = async () => {
    const problem = await setServer(value).catch(() => ({ message: "Chưa đổi được máy chủ. Hãy thử lại." }));
    setError(problem?.message ?? "");
    if (!problem) setOpen(false);
  };
  return (
    <>
      <button
        type="button"
        aria-expanded={open}
        onClick={(event) => {
          takeFocus(event);
          setOpen(!open);
        }}
        className="min-h-44 self-center rounded-control px-16 text-muted transition-colors hover:bg-surface-hover active:bg-surface-pressed"
      >
        Máy chủ
      </button>
      {open && (
        <form
          noValidate
          className="flex flex-col gap-16"
          onSubmit={(event) => {
            event.preventDefault();
            void save();
          }}
        >
          <Input
            label="Địa chỉ máy chủ"
            inputMode="url"
            error={error}
            value={value}
            onChange={(next) => {
              setValue(next);
              setError("");
            }}
          />
          <Secondary label="Lưu" submit wide />
        </form>
      )}
    </>
  );
}
