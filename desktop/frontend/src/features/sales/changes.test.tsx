import { act, waitFor } from "@testing-library/react";
import { expect, test } from "vitest";
import type { Shop } from "@/test/shop";
import { openShift } from "@/test/shop-orders";
import { collect, line, lines, open, reason, sampleShop, tile, total } from "./testing";

const productOf = (shop: Shop, name: string) => {
  const product = shop.menu.products.find((p) => p.name === name);
  if (!product) throw new Error(`không có ${name}`);
  return product;
};

test("quản lý đổi menu ở máy khác: giá được tính lại, dòng hết hàng báo ngay mà không bị bỏ", async () => {
  const { shop, host, add } = await open();
  await add("Trà đá");
  await add("Cà phê sữa đá");
  await waitFor(() => expect(collect()).toBeEnabled());
  for (const variant of productOf(shop, "Cà phê sữa đá").variants) variant.price = 32_000;
  act(() => host.change(["menu"]));
  expect(await line(1).findByText("Giá vừa đổi, trước là 29.000đ")).toBeInTheDocument();
  expect(total()).toBe("37.000đ");

  Object.assign(productOf(shop, "Trà đá"), { sold_out: true });
  act(() => host.change(["menu"]));
  expect(await line(0).findByText(/hết hàng/i)).toBeInTheDocument();
  await waitFor(() => expect(reason()).toBe("Có món không bán được"));
  expect(tile("Trà đá")).toBeDisabled();
  expect(lines()).toHaveLength(2);
});

test("mở ca ở máy khác thì thu tiền được ngay", async () => {
  const shop = sampleShop();
  shop.shift = null;
  const { host, add } = await open({ shop });
  await add("Trà đá");
  await waitFor(() => expect(reason()).toBe("Chưa mở ca"));
  shop.shift = openShift();
  act(() => host.change(["shifts"]));
  await waitFor(() => expect(collect()).toBeEnabled());
});
