import { UsersIcon } from "@phosphor-icons/react/dist/csr/Users";
import { act, screen, within } from "@testing-library/react";
import { beforeEach } from "vitest";
import type { Permission, Schemas } from "@/platform/api";
import type { Screen } from "@/platform/screen";
import { FakeHost, staff } from "@/test/host";
import { renderApp } from "@/test/render";
import { ShiftServer } from "@/test/shift-server";
import { resetShiftWork } from "./api/useShiftWork";
import shiftScreen from "./screen";

beforeEach(resetShiftWork);

export const cashier: Permission[] = ["orders.sell", "orders.read", "shifts.operate"];
export const manager: Permission[] = [...cashier, "shifts.read"];

const other = (id: string, title: string): Screen => ({
  id,
  title,
  order: 90,
  icon: UsersIcon,
  component: () => <h1>Màn {title}</h1>,
});

interface Setup {
  server?: ShiftServer;
  permissions?: Permission[];
  username?: string;
  /** App có màn Đơn hàng. */
  orders?: boolean;
}

/** Mở màn Ca trong app thật. Gọi lại sau `quit` thì như mở lại app: chỉ còn những gì đã nằm trên đĩa. */
export async function show({
  server = new ShiftServer(),
  permissions = cashier,
  username = "lan",
  orders = false,
}: Setup = {}) {
  const host = FakeHost.current;
  const name = { lan: "Lan", hoa: "Hoa" }[username] ?? username;
  const person = staff(username, permissions, name);
  host.accounts = [...host.accounts.filter((a) => a.id !== person.id), person];
  host.signIn(person);
  server.install();
  const screens = [shiftScreen, other("other", "Màn khác"), ...(orders ? [other("orders", "Đơn hàng")] : [])];
  const view = await renderApp(screens);
  const { user } = view;
  const click = async (label: string | RegExp, role = "button") => user.click(await find(label, role));
  const fill = async (label: string, text: string) => {
    const input = await find(label, "textbox");
    await user.clear(input);
    if (text) await user.type(input, text);
  };
  return {
    ...view,
    server,
    click,
    fill,
    /** Bấm nút trong hộp hỏi lại. */
    confirm: async (label: string) =>
      user.click(within(await screen.findByRole("alertdialog")).getByRole("button", { name: label })),
    openTab: (label: string) => click(label, "tab"),
    /** Tắt app: bộ nhớ mất, đĩa còn. */
    quit: () => {
      view.unmount();
      resetShiftWork();
    },
  };
}

type View = Awaited<ReturnType<typeof show>>;

const find = (name: string | RegExp, role: string) => screen.findByRole(role, { name });

/** Ca đang mở với 500.000đ, thu 50.000, chi 30.000 và 120.000 tiền mặt đã bán: đáng có 640.000. */
export function busyServer(): ShiftServer {
  const server = new ShiftServer();
  const lan = { id: "id-lan", display_name: "Lan" };
  server.open(500_000, lan);
  server.move("ca-1", { kind: "in", amount: 50_000, reason: "Tiền lẻ" }, lan);
  server.move("ca-1", { kind: "out", amount: 30_000, reason: "Mua đá" }, lan);
  server.cashSales = 120_000;
  return server;
}

/** Vào bước đếm rồi nhập tổng. */
export async function enterTotal({ click, fill, openTab }: View, total: string, button = "Đếm két") {
  await click(button);
  await openTab("Nhập tổng");
  await fill("Tổng tiền trong két", total);
}

/** Đếm lần đầu và đồng ý ngừng bán. */
export async function countFirst(view: View, total: string) {
  await enterTotal(view, total);
  await view.click("Ghi lần đếm");
  await view.confirm("Ngừng bán và ghi");
}

export async function countAgain(view: View, total: string) {
  await enterTotal(view, total, "Đếm lại");
  await view.click("Ghi lần đếm");
  await view.confirm("Ghi lần đếm");
}

/** Máy khác vừa đổi ca hoặc đơn. */
export const announce = (...topics: Schemas["ChangeTopic"][]) => act(() => FakeHost.current.change(topics));

/** Số đáng có của `busyServer`, viết theo mọi cách mà màn hình có thể để lộ. */
export const secrets = /640[.,]?000|660[.,]?000|120[.,]?000|đáng có|chênh lệch|thiếu|thừa/i;

/** Mọi chữ đang hiện, gồm cả chữ chỉ dành cho trình đọc màn hình và gợi ý trong ô. */
export const everything = (): string =>
  [
    document.body.textContent,
    ...[...document.querySelectorAll("*")].flatMap((e) =>
      ["aria-label", "title", "placeholder", "aria-description"].map((name) => e.getAttribute(name) ?? ""),
    ),
  ].join(" ");
