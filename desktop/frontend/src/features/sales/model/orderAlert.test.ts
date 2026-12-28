import { expect, test } from "vitest";
import { orderAlert, priceKey } from "./orderAlert";
import type { OrderLine } from "./orderLines";

const row = (id: string, patch: Partial<OrderLine> = {}): OrderLine => ({
  line: {
    id,
    product_id: id,
    product_name: id,
    variant_id: id,
    variant_name: "M",
    modifiers: [],
    quantity: 1,
    note: "",
  },
  name: id,
  options: "",
  problem: null,
  ...patch,
});
const input = { variant_id: "v", quantity: 1, modifier_ids: [], note: "" };
const dearer = { price: { input, unit_price: 2000, total: 2000, before: 1000 } };
const none = new Set<string>();

test("không có gì đổi thì không báo", () => {
  expect(orderAlert([row("Latte")], none)).toBeNull();
});

test("món không bán được đứng trước giá đổi, và nêu số món còn lại", () => {
  const out = { problem: { text: "Hết hàng", fix: "remove" as const } };
  expect(orderAlert([row("Latte", dearer), row("Trà", out)], none)).toMatchObject({
    line: "Trà",
    text: "Trà: Hết hàng",
  });
  expect(orderAlert([row("Trà", out), row("Bánh", out)], none)?.text).toBe("Trà: Hết hàng, và 1 món khác");
});

test("lời của server đã có tên món thì không nhắc tên hai lần", () => {
  const said = { problem: { text: "Trà đã hết hàng", fix: "edit" as const } };
  expect(orderAlert([row("Trà", said)], none)?.text).toBe("Trà đã hết hàng");
});

test("giá đã xem thì thôi báo, đổi thêm lần nữa thì báo lại", () => {
  const latte = row("Latte", dearer);
  expect(orderAlert([latte, row("Trà", dearer)], none)?.text).toBe("Giá Latte và 1 món khác vừa đổi");
  const seen = new Set([priceKey(latte)]);
  expect(orderAlert([latte], seen)).toBeNull();
  expect(orderAlert([row("Latte", { price: { ...dearer.price, unit_price: 3000 } })], seen)?.line).toBe("Latte");
});
