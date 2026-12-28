import { CheckCircleIcon } from "@phosphor-icons/react/dist/csr/CheckCircle";
import { SignOutIcon } from "@phosphor-icons/react/dist/csr/SignOut";
import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { WifiSlashIcon } from "@phosphor-icons/react/dist/csr/WifiSlash";
import { roleNames } from "@/features/staff";
import { logout, setRefused, useSession } from "@/platform/session";
import { askUnsaved } from "@/platform/unsaved";
import { Secondary } from "@/shared/ui/Button";
import { Notice } from "@/shared/ui/Notice";

/**
 * Góc dưới thanh bên: tình trạng app, người đang dùng và nút đăng xuất. Tình trạng nằm ở đây, trên một chỗ giữ sẵn, để
 * báo mất kết nối không xô nội dung đang làm dở.
 */
export function Account({ closed, onRead }: { closed: string; onRead: () => void }) {
  const { refused, required_version, online, staff } = useSession();
  // Việc ghi bị từ chối là điều người dùng cần biết hơn; màn đóng lại thì họ đã thấy.
  const said = refused
    ? "Bạn không còn quyền làm việc vừa gửi, nên việc đó chưa được thực hiện."
    : closed && `Bạn không còn quyền dùng màn ${closed}, nên màn đó đã đóng.`;
  return (
    <section aria-label="Tài khoản và kết nối" className="flex shrink-0 flex-col gap-12 border-t border-line pt-12">
      {said && (
        <>
          <Notice tone="danger" icon={WarningCircleIcon} alert>
            {said}
          </Notice>
          <Secondary
            label="Đóng"
            onClick={() => {
              setRefused(false);
              onRead();
            }}
          />
        </>
      )}
      {required_version && (
        <Notice tone="warning" icon={WarningCircleIcon}>
          Cần cập nhật ứng dụng
        </Notice>
      )}
      <Notice tone={online ? "neutral" : "warning"} icon={online ? CheckCircleIcon : WifiSlashIcon}>
        {online ? "Đã kết nối" : "Mất kết nối"}
      </Notice>
      <div className="flex flex-col gap-4 px-8">
        <p title={staff?.display_name} className="line-clamp-2 font-semibold wrap-break-word">
          {staff?.display_name}
        </p>
        <p className="text-small text-muted">{roleNames(staff?.roles ?? [])}</p>
      </div>
      <Secondary label="Đăng xuất" icon={SignOutIcon} wide onClick={() => askUnsaved(() => void logout())} />
    </section>
  );
}
