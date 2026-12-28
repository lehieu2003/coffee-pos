import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { ErrorBoundary } from "@/shared/ui/ErrorBoundary";
import { resetToasts } from "@/shared/ui/Toasts";
import type { Screen } from "@/platform/screen";
import { useSession } from "@/platform/session";
import { Login, Relogin } from "@/features/auth/Login";
import { createShell, Shell } from "./Shell";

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

function Visit({ screens }: { screens: Screen[] }) {
  const { online } = useSession();
  const [shell] = useState(() => createShell(screens));
  const [queries] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          // Phần Go biết có mạng hay không, trình duyệt thì không: quán vẫn chạy khi không có Internet.
          queries: { networkMode: "always", retry: false },
          mutations: { networkMode: "always", retry: false },
        },
      }),
  );

  const wasOnline = useRef(online);
  useEffect(() => {
    if (online && !wasOnline.current) void queries.invalidateQueries();
    wasOnline.current = online;
  }, [online, queries]);

  useEffect(
    () => () => {
      queries.clear();
      resetToasts();
    },
    [queries],
  );

  return (
    <QueryClientProvider client={queries}>
      <Shell shell={shell} />
    </QueryClientProvider>
  );
}
