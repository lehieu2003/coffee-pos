import { expect, test } from "vitest";
import type { MenuStore } from "@/test/shop-menu";
import type { CartItem } from "../cart";
import { sampleMenu } from "../fixtures";
import { buildCatalog } from "./catalog";
import { lineProblem } from "./lineProblem";

const tea: CartItem = {
  product_id: "Trà đào",
  product_name: "Trà đào",
  variant_id: "Trà đào M",
  variant_name: "M",
  modifiers: [
    { id: "Đường 50% đường", name: "50% đường" },
    { id: "Topping Thạch", name: "Thạch" },
  ],
  quantity: 1,
  note: "",
};

const product = (menu: MenuStore) => menu.products[3] ?? {};
const sugar = (menu: MenuStore) => menu.modifier_groups[0];
const topping = (menu: MenuStore) => menu.modifier_groups[1];

test.each<[string, (menu: MenuStore) => void, { text: string; fix: "remove" | "edit" } | null]>([
  ["không đổi gì", () => {}, null],
  ["món hết hàng", (m) => Object.assign(product(m), { sold_out: true }), { text: "Hết hàng", fix: "remove" }],
  ["món ngừng bán", (m) => Object.assign(product(m), { active: false }), { text: "Đã ngừng bán", fix: "remove" }],
  [
    "danh mục ngừng bán",
    (m) => Object.assign(m.categories[1] ?? {}, { active: false }),
    { text: "Đã ngừng bán", fix: "remove" },
  ],
  [
    "size ngừng bán",
    (m) => m.products[3]?.variants.splice(0, 1, { id: "L", name: "L", price: 1, position: 0, active: true }),
    { text: "Size M đã ngừng bán", fix: "edit" },
  ],
  [
    "tùy chọn hết hàng",
    (m) => Object.assign(topping(m)?.modifiers[1] ?? {}, { sold_out: true }),
    { text: "Thạch đã hết", fix: "edit" },
  ],
  [
    "tùy chọn ngừng dùng",
    (m) => Object.assign(topping(m)?.modifiers[1] ?? {}, { active: false }),
    { text: "Thạch đã ngừng dùng", fix: "edit" },
  ],
  [
    "nhóm giờ cần nhiều hơn",
    (m) => Object.assign(sugar(m) ?? {}, { min_select: 2, max_select: 2 }),
    { text: "Cần chọn lại Đường", fix: "edit" },
  ],
  [
    "nhóm giờ cho chọn ít hơn",
    (m) => Object.assign(sugar(m) ?? {}, { min_select: 0, max_select: 0 }),
    { text: "Cần chọn lại Đường", fix: "edit" },
  ],
])("%s", (_, change, expected) => {
  const menu = sampleMenu();
  change(menu);
  expect(lineProblem(buildCatalog(menu.shown(false)), tea)).toEqual(expected);
});
