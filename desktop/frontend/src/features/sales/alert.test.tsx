import { screen, waitFor } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import { reconnect } from "@/test/list";
import { button, line, open, total } from "./testing";

test("giá đổi: cuối đơn nêu tên món; bấm thì cuộn đến dòng đó và lời báo hết", async () => {
  const { shop, user, add } = await open();
  await add();
  await add("Trà đá");
  await waitFor(() => expect(total()).toBe("34.000đ"));
  Object.assign(shop.menu.products[0]?.variants[0] ?? {}, { price: 32_000 });
  reconnect();
  const alert = await screen.findByRole("button", { name: /^Giá Cà phê sữa đá vừa đổi/ });
  const scroll = vi.spyOn(Element.prototype, "scrollIntoView");
  await user.click(alert);
  expect(scroll.mock.contexts).toContain(screen.getByRole("list", { name: "Món trong đơn" }).children[0]);
  scroll.mockRestore();
  expect(line(0).getByRole("button", { name: /^Sửa/ })).toHaveFocus();
  expect(screen.queryByRole("button", { name: /^Giá/ })).not.toBeInTheDocument();
  expect(line(0).getByText("Giá vừa đổi, trước là 29.000đ")).toBeInTheDocument();
});

test("món hết hàng: cuối đơn nêu tên món đến khi xử lý xong", async () => {
  const { shop, user, add } = await open();
  await add();
  await add("Trà đá");
  Object.assign(shop.menu.products[4] ?? {}, { sold_out: true });
  reconnect();
  await user.click(await screen.findByRole("button", { name: /^Trà đá: Hết hàng/ }));
  expect(button("Bỏ Trà đá")).toHaveFocus();
  await user.click(button("Bỏ Trà đá"));
  expect(screen.queryByRole("button", { name: /^Trà đá: Hết hàng/ })).not.toBeInTheDocument();
});
