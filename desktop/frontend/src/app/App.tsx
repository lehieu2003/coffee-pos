import { ErrorBoundary } from "@/shared/ui/ErrorBoundary";
import type { Screen } from "@/platform/screen";
import { useSession } from "@/platform/session";
import { Login, Relogin } from "@/features/auth";
import { Visit } from "./Visit";

/**
 * Màn đăng nhập, hoặc khung app khi đã đăng nhập. Hết phiên thì hộp đăng nhập lại đè lên app mà không đóng nó. Người
 * khác đăng nhập là lượt dùng mới: app và mọi dữ liệu đã tải được dựng lại từ đầu.
 */
export function App({ screens }: { screens: Screen[] }) {
  const { staff, visit } = useSession();
  return (
    <ErrorBoundary message="Ứng dụng gặp lỗi. Hãy mở lại để tiếp tục.">
      {staff ? <Visit key={visit} screens={screens} /> : <Login />}
      <Relogin />
    </ErrorBoundary>
  );
}
