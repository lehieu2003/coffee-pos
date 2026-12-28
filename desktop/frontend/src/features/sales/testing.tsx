import { act, screen, within } from "@testing-library/react";
import { type ComponentType, useState } from "react";
import type { Permission } from "@/platform/api";
import type { Screen } from "@/platform/screen";
import { renderScreen } from "@/test/render";
import { Shop } from "@/test/shop";
import { sampleMenu } from "./fixtures";
import sales, { type CheckoutProps, SalesScreen } from "./screen";

export const cashier: Permission[] = ["menu.read", "orders.sell", "orders.read", "shifts.operate"];

/** Phần thu tiền giả: hiện tổng nó nhận được, và báo đã xong. */
function FakeCheckout({ quote, onDone }: CheckoutProps) {
  const [opened] = useState(quote.total);
  return (
    <>
      <h1>Thu {opened}</h1>
      <button type="button" className="min-h-44" onClick={onDone}>
        Xong
      </button>
    </>
  );
}

const withCheckout = (Checkout: ComponentType<CheckoutProps>): Screen => ({
  ...sales,
  component: () => <SalesScreen Checkout={Checkout} />,
});

/** Server có menu mẫu, và "lan" là thu ngân. */
export function sampleShop(permissions = cashier): Shop {
  const shop = new Shop();
  shop.menu = sampleMenu();
  Object.assign(shop.person("lan", "Lan", ["cashier"]), { permissions });
  return shop;
}

/** Mở màn bán hàng có phần thu tiền giả, và chờ menu. */
export async function open({ shop = sampleShop(), checkout = true, wait = true } = {}) {
  shop.install();
  const me = shop.staff[0];
  const view = await renderScreen(checkout ? withCheckout(FakeCheckout) : sales, me?.permissions);
  if (wait) await screen.findByRole("button", { name: /^Latte/ });
  const { user } = view;
  const click = (name: string | RegExp) => user.click(button(name));
  /** Thêm món một size vào đơn. */
  const add = (name = "Cà phê sữa đá") => user.click(tile(name));
  return { ...view, shop, click, add };
}

export const button = (name: string | RegExp) => screen.getByRole<HTMLButtonElement>("button", { name });
export const tile = (name: string) =>
  within(screen.getByRole("group", { name: "Món" })).getByRole("button", { name: new RegExp(`^${name}`) });
export const collect = () => button("Thu tiền (F9)");
export const order = () => screen.getByRole("list", { name: "Món trong đơn" });
export const lines = () =>
  within(screen.queryByRole("list", { name: "Món trong đơn" }) ?? document.createElement("ul"))
    .queryAllByRole("listitem")
    .filter((row) => !within(row).queryByRole("button", { name: /^Hoàn tác/ }));
/** Dòng thứ n trong đơn, tính từ 0. */
export const line = (n = 0) => {
  const found = lines()[n];
  if (!found) throw new Error(`đơn không có dòng ${n}`);
  return within(found);
};
/** Ngừng bấm đủ lâu để lần bấm sau không bị coi là bấm đúp. */
export const rest = () => act(() => new Promise((next) => setTimeout(next, 550)));
export const search = () => screen.getByRole("searchbox", { name: "Tìm món" });
/** Tổng đang hiện, rỗng khi chưa có. */
export const total = () => screen.getByRole("status", { name: "Tổng tiền" }).textContent;
/** Lý do nút thu tiền bị khóa. */
export const reason = () => screen.getByRole("status", { name: "Lý do chưa thu được tiền" }).textContent;
