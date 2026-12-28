import { UsersIcon } from "@phosphor-icons/react/dist/csr/Users";
import { act, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, vi } from "vitest";
import type { Schemas } from "@/platform/api";
import type { Screen } from "@/platform/screen";
import { FakeHost } from "@/test/host";
import { renderApp } from "@/test/render";
import { Shop } from "@/test/shop";
import staffScreen from "./screen";

export const staleText = "Chưa tải lại được danh sách. Thông tin có thể đã cũ.";

const other: Screen = {
  id: "other",
  title: "Màn khác",
  order: 90,
  icon: UsersIcon,
  component: () => <h1>Nội dung khác</h1>,
};

/** Quán có quản lý Chủ Quán đang dùng app và thu ngân Lan Anh. */
export function sample(): Shop {
  const shop = new Shop();
  shop.person("chu", "Chủ Quán", ["manager"]);
  shop.person("lan", "Lan Anh", ["cashier"]);
  return shop;
}

/** Mở màn Nhân viên trong app thật, không chờ danh sách. */
export async function show(shop = sample()) {
  const host = FakeHost.current;
  host.accounts = shop.staff.map((person) => ({ ...person }));
  const [me] = host.accounts;
  if (me) host.signIn(me);
  shop.install();
  const view = await renderApp([staffScreen, other]);
  const { user } = view;
  const click = (name: string, role = "button") => user.click(screen.getByRole(role, { name }));
  const fill = async (name: string, text: string) => {
    await user.clear(field(name));
    if (text) await user.type(field(name), text);
  };
  return {
    ...view,
    shop,
    click,
    fill,
    toggle: (role: string) => click(role, "checkbox"),
    /** Mở khung sửa của một người và chờ lần tải lại đi kèm. */
    openRow: async (name: string) => {
      await click(name, "row");
      await settle();
    },
    fillNew: async () => {
      await click("Thêm nhân viên");
      await fill("Tên hiển thị", "Bình");
      await fill("Tên đăng nhập", "binh");
      await fill("Mật khẩu", "mat-khau-moi");
      await click("Thu ngân", "checkbox");
    },
    save: () => click("Lưu"),
  };
}

export async function open(shop = sample()) {
  const view = await show(shop);
  await screen.findByRole("grid", { name: "Nhân viên" });
  return view;
}

const passwords = ["Mật khẩu", "Mật khẩu mới", "Mật khẩu hiện tại"];

export const field = (name: string): HTMLInputElement =>
  passwords.includes(name)
    ? screen.getByLabelText<HTMLInputElement>(name)
    : screen.getByRole<HTMLInputElement>(name === "Tìm nhân viên" ? "searchbox" : "textbox", { name });
export const row = (name: string) => screen.getByRole("row", { name });
export const box = (role: string) => screen.getByRole("checkbox", { name: role });
export const missing = (...texts: (string | RegExp)[]) => {
  for (const text of texts) expect(screen.queryByText(text)).not.toBeInTheDocument();
};
/** Tên các hàng của bảng, từ trên xuống, bỏ hàng tiêu đề cột. */
export const rows = () =>
  screen
    .getAllByRole("row")
    .slice(1)
    .map((element) => element.ariaLabel ?? element.textContent);

/** Chờ `op` được gọi đủ `n` lần, và chỉ `n` lần. */
export async function calls<B = Schemas["StaffUpdate"]>(shop: Shop, op: string, n: number): Promise<B[]> {
  await waitFor(() => expect(shop.of(op).length).toBeGreaterThanOrEqual(n));
  await settle();
  expect(shop.of(op)).toHaveLength(n);
  return shop.of(op).map((call) => call.body as B);
}
/** Để các kết quả đang trên đường về kịp hiện ra. */
export const settle = () => act(() => vi.advanceTimersByTimeAsync(50));
/** Tua qua ba nhịp tự tải lại. */
export const wait = () => act(() => vi.advanceTimersByTimeAsync(15_000));

/** Đồng hồ giả của một file test: chạy như thật, và tua được để thử việc tự tải lại. */
export function fakeClock(): void {
  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
  });
  afterEach(() => {
    vi.useRealTimers();
  });
}
