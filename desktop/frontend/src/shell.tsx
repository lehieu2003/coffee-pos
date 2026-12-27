import { CheckCircleIcon } from "@phosphor-icons/react/dist/csr/CheckCircle";
import { SignOutIcon } from "@phosphor-icons/react/dist/csr/SignOut";
import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { WifiSlashIcon } from "@phosphor-icons/react/dist/csr/WifiSlash";
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
  useBlocker,
  useRouter,
  useRouterState,
} from "@tanstack/react-router";
import { createContext, use, useEffect, useMemo, useRef, useState } from "react";
import { Glyph, ignoreHeld, Secondary, takeFocus } from "@/components/button";
import { Confirm } from "@/components/confirm";
import { ErrorBoundary } from "@/components/error-boundary";
import { Notice } from "@/components/feedback";
import { Toasts } from "@/components/toast";
import type { Schemas } from "@/lib/api";
import type { Screen } from "@/lib/screen";
import { logout, setRefused, useSession } from "@/lib/session";
import { answer, askUnsaved, useAsking } from "@/lib/unsaved";

const roleNames: Record<Schemas["Role"], string> = {
  cashier: "Thu ngân",
  barista: "Pha chế",
  server: "Giao đồ",
  manager: "Quản lý",
};

const Screens = createContext<Screen[]>([]);

/** Tạo khung app cho một lượt dùng, với mỗi màn là một đường dẫn `/<id>`. */
export function createShell(screens: Screen[]) {
  const sorted = [...screens].sort((a, b) => a.order - b.order);
  const root = createRootRoute({ component: Frame });
  const routes = sorted.map(({ id, component: View }) =>
    createRoute({ getParentRoute: () => root, path: `/${id}`, component: () => <View /> }),
  );
  const router = createRouter({
    routeTree: root.addChildren(routes),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    defaultNotFoundComponent: () => null,
    // Lỗi của màn được ErrorBoundary trong Frame giữ.
    defaultErrorComponent: ({ error }) => {
      throw error;
    },
  });
  return { router, screens: sorted };
}

/** Khung app sau khi đăng nhập: danh sách màn hình, người dùng, trạng thái kết nối và lời báo. */
export function Shell({ shell }: { shell: ReturnType<typeof createShell> }) {
  return (
    <Screens value={shell.screens}>
      <RouterProvider router={shell.router} />
    </Screens>
  );
}

function Frame() {
  const { can } = useSession();
  const screens = use(Screens);
  const allowed = useMemo(() => screens.filter((screen) => can(screen.permission)), [screens, can]);
  const router = useRouter();
  const id = useRouterState({ select: (state) => state.location.pathname.slice(1) });
  const open = allowed.find((screen) => screen.id === id);
  /** Tên màn vừa phải đóng vì người dùng mất quyền, rỗng khi không có hoặc đã đọc lời báo. */
  const [closed, setClosed] = useState("");

  const lost = open ? undefined : screens.find((screen) => screen.id === id);
  if (lost && closed !== lost.title) setClosed(lost.title);
  const first = allowed[0]?.id ?? "";
  const main = useRef<HTMLElement>(null);
  const isLost = lost !== undefined;
  useEffect(() => {
    // Màn hoặc mục đang có focus vừa biến mất. Phần còn lại, như hộp đăng nhập lại, thì giữ focus của nó.
    if (isLost && document.activeElement === document.body) main.current?.focus();
  }, [isLost]);
  useEffect(() => {
    // Màn đã đóng thì không còn gì để hỏi.
    if (!open && id !== first) void router.navigate({ to: `/${first}`, replace: true, ignoreBlocker: true });
  }, [open, id, first, router]);

  // Mọi lối đổi màn đều qua đây, kể cả khi một màn tự mở màn khác.
  useBlocker({
    shouldBlockFn: () =>
      new Promise((resolve) => {
        askUnsaved(
          () => resolve(false),
          () => resolve(true),
        );
      }),
    enableBeforeUnload: false,
  });

  return (
    <div className="flex h-full">
      {/* Chữ to hoặc cửa sổ thấp thì cả thanh cuộn, để nút nào cũng tới được bằng chuột. */}
      <div className="flex w-sidebar shrink-0 flex-col gap-12 overflow-y-auto border-r border-line bg-surface p-12">
        <nav aria-label="Màn hình" className="flex shrink-0 grow flex-col gap-8">
          {allowed.map((screen) => (
            <button
              key={screen.id}
              type="button"
              aria-current={screen === open ? "page" : undefined}
              onKeyDown={ignoreHeld}
              onClick={(event) => {
                takeFocus(event);
                if (screen !== open) void router.navigate({ to: `/${screen.id}` });
              }}
              className="flex min-h-44 shrink-0 items-center gap-12 rounded-control px-12 text-left font-medium transition-colors hover:bg-surface-hover active:bg-surface-pressed aria-[current=page]:bg-accent-tint aria-[current=page]:text-accent"
            >
              <Glyph icon={screen.icon} />
              <span className="min-w-0 wrap-break-word">{screen.title}</span>
            </button>
          ))}
        </nav>
        <Account closed={closed} onRead={() => setClosed("")} />
      </div>
      <main ref={main} tabIndex={-1} className="-outline-offset-2 flex h-full min-w-0 grow flex-col">
        {open ? (
          <ErrorBoundary key={open.id} message="Màn hình này gặp lỗi. Các màn khác vẫn dùng được.">
            <Outlet />
          </ErrorBoundary>
        ) : (
          first === "" && <h1 className="m-auto text-muted">Tài khoản này chưa có màn hình nào</h1>
        )}
      </main>
      <Toasts />
      <UnsavedDialog />
    </div>
  );
}

/**
 * Góc dưới thanh bên: tình trạng app, người đang dùng và nút đăng xuất. Tình trạng nằm ở đây, trên một chỗ giữ sẵn, để
 * báo mất kết nối không xô nội dung đang làm dở.
 */
function Account({ closed, onRead }: { closed: string; onRead: () => void }) {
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
        <p className="text-small text-muted">
          {staff?.roles
            .map((role) => roleNames[role as Schemas["Role"]])
            .filter(Boolean)
            .join(", ")}
        </p>
      </div>
      <Secondary label="Đăng xuất" icon={SignOutIcon} onClick={() => askUnsaved(() => void logout())} />
    </section>
  );
}

/** Hộp hỏi trước khi bỏ nội dung chưa lưu, dùng chung cho mọi màn. */
function UnsavedDialog() {
  const asking = useAsking();
  return (
    <Confirm
      open={asking !== null}
      title={asking?.question.title ?? ""}
      message={asking?.question.message}
      action={asking?.question.action ?? ""}
      dangerous
      onConfirm={() => answer(true)}
      onCancel={() => answer(false)}
    />
  );
}
