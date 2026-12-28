import { UsersIcon } from "@phosphor-icons/react/dist/csr/Users";
import { screen } from "@testing-library/react";
import type { Screen } from "@/platform/screen";
import { FakeHost } from "@/test/host";
import { settle } from "@/test/list";
import { renderApp } from "@/test/render";
import { Shop } from "@/test/shop";
import staffScreen from "./screen";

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
/** Tên các hàng của bảng, từ trên xuống, bỏ hàng tiêu đề cột. */
export const rows = () =>
  screen
    .getAllByRole("row")
    .slice(1)
    .map((element) => element.ariaLabel ?? element.textContent);
