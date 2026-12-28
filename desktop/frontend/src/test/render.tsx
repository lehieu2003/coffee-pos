import { render } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { App } from "@/app/App";
import type { Permission } from "@/platform/api";
import type { Screen } from "@/platform/screen";
import { startSession } from "@/platform/session";
import { watchClosing } from "@/platform/unsaved";
import { checkAccessibility } from "./axe";
import { FakeHost, staff } from "./host";

/** Dựng cả app với các màn cho trước, theo trạng thái của `FakeHost.current`. */
export async function renderApp(screens: Screen[]) {
  const host = FakeHost.current;
  await startSession();
  watchClosing();
  const user = userEvent.setup();
  const view = render(<App screens={screens} />);
  await checkAccessibility();
  return { host, user, ...view };
}

/**
 * Dựng một màn trong app thật, với nhân viên "lan" đang đăng nhập và có các quyền cho trước. axe tự chạy lúc vừa dựng và
 * khi test xong. Trả lời API bằng `handle(http.get(at("/v1/..."), ...))` trước khi gọi.
 */
export async function renderScreen(
  screen: Screen,
  permissions: Permission[] = screen.permission ? [screen.permission] : [],
) {
  const lan = staff("lan", permissions, "Lan");
  const host = FakeHost.current;
  host.accounts.push(lan);
  host.signIn(lan);
  return renderApp([screen]);
}
