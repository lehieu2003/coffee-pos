import { Outlet, useBlocker, useRouter, useRouterState } from "@tanstack/react-router";
import { use, useEffect, useMemo, useRef, useState } from "react";
import { ErrorBoundary } from "@/shared/ui/ErrorBoundary";
import { useSession } from "@/platform/session";
import { askUnsaved } from "@/platform/unsaved";
import { ignoreHeld, takeFocus } from "@/shared/ui/press";
import { Glyph } from "@/shared/ui/Glyph";
import { Toasts } from "@/shared/ui/Toasts";
import { Screens } from "./screensContext";
import { Account } from "./Account";
import { UnsavedDialog } from "./UnsavedDialog";

export function Frame() {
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
