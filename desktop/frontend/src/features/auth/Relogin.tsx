import { SignOutIcon } from "@phosphor-icons/react/dist/csr/SignOut";
import { useRef } from "react";
import { Dialog } from "@/shared/ui/Dialog";
import { logout, useSession } from "@/platform/session";
import { useHasUnsaved } from "@/platform/unsaved";
import { Secondary } from "@/shared/ui/Button";
import { useLogin } from "./api";
import { Credentials } from "./components/Credentials";

/**
 * Hộp đăng nhập lại khi hết phiên, đè lên màn đang dở mà không đóng nó. Hộp không đóng được; người bị khóa, người khác
 * đến dùng máy và app quá cũ thì thoát bằng "Đăng xuất".
 */
export function Relogin() {
  const { needs_login, staff } = useSession();
  const unsaved = useHasUnsaved();
  const data = useLogin();
  const passwordInput = useRef<HTMLInputElement>(null);
  return (
    <Dialog open={needs_login && staff !== null} title="Phiên đăng nhập đã hết hạn" first={passwordInput} above>
      <Credentials username={staff?.username ?? ""} passwordInput={passwordInput} data={data} />
      {unsaved && <p>Đăng xuất sẽ bỏ nội dung chưa lưu.</p>}
      <Secondary label="Đăng xuất" icon={SignOutIcon} wide onClick={() => void logout()} />
    </Dialog>
  );
}
