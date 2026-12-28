import { describe, expect, test } from "vitest";
import { sampleMenu } from "../fixtures";
import { buildCatalog, type Item } from "./catalog";
import { checkQuantity, unmet, startChoice, toCartItem, toggle } from "./choice";

function item(name: string, menu = sampleMenu()): Item {
  const found = buildCatalog(menu.shown(false)).items.get(name);
  if (!found) throw new Error(name);
  return found;
}
const group = (of: Item, name: string) => {
  const found = of.groups.find((g) => g.name === name);
  if (!found) throw new Error(name);
  return found;
};

const lacking = (...of: Parameters<typeof unmet>) => unmet(...of).map((part) => part.name);

describe("chọn món", () => {
  test("một size thì chọn sẵn, nhiều size thì phải chọn để không bán nhầm size", () => {
    expect(startChoice(item("Trà đá")).variant).toBe("Trà đá M");
    const latte = item("Latte");
    expect(startChoice(latte).variant).toBeNull();
    expect(lacking(latte, startChoice(latte))).toEqual(["Size"]);
  });

  test("thiếu nhóm nào thì nói tên nhóm đó", () => {
    const tea = item("Trà đào");
    const choice = startChoice(tea);
    expect(lacking(tea, choice)).toEqual(["Đường"]);
    const chosen = { ...choice, modifiers: toggle(group(tea, "Đường"), choice.modifiers, "Đường 50% đường") };
    expect(lacking(tea, chosen)).toEqual([]);
  });

  test("nhiều hơn số được chọn thì cũng chưa đạt, và nói được chọn bao nhiêu", () => {
    const menu = sampleMenu();
    Object.assign(menu.modifier_groups[1] ?? {}, { max_select: 1 });
    const coffee = item("Cà phê sữa đá", menu);
    const choice = { ...startChoice(coffee), modifiers: ["Topping Thạch", "Topping Trân châu"] };
    expect(unmet(coffee, choice)).toEqual([{ id: "Topping", name: "Topping", max: 1 }]);
    expect(unmet(coffee, { ...choice, modifiers: ["Topping Thạch"] })).toEqual([]);
  });

  test("nhóm chọn một thì bấm cái khác là đổi, bấm lại thì bỏ", () => {
    const sugar = group(item("Trà đào"), "Đường");
    const one = toggle(sugar, ["Topping Thạch"], "Đường 50% đường");
    const other = toggle(sugar, one, "Đường 100% đường");
    expect(other).toEqual(["Topping Thạch", "Đường 100% đường"]);
    expect(toggle(sugar, other, "Đường 100% đường")).toEqual(["Topping Thạch"]);
  });

  test("nhóm chọn nhiều đã đủ thì không nhận thêm", () => {
    const topping = group(item("Trà đào"), "Topping");
    const two = toggle(topping, toggle(topping, [], "Topping Thạch"), "Topping Trân châu");
    expect(toggle(topping, two, "Topping Kem cheese")).toEqual(two);
  });

  test("thành món trong giỏ: tùy chọn theo thứ tự của menu, kèm tên để hiện", () => {
    const tea = item("Trà đào");
    const choice = { ...startChoice(tea), modifiers: ["Topping Thạch", "Đường 50% đường"], quantity: 2, note: "nóng" };
    expect(toCartItem(tea, choice)).toEqual({
      product_id: "Trà đào",
      product_name: "Trà đào",
      variant_id: "Trà đào M",
      variant_name: "M",
      modifiers: [
        { id: "Đường 50% đường", name: "50% đường" },
        { id: "Topping Thạch", name: "Thạch" },
      ],
      quantity: 2,
      note: "nóng",
    });
    expect(toCartItem(item("Latte"), startChoice(item("Latte")))).toBeNull();
  });

  test("sửa một dòng: chỉ giữ những gì còn bán", () => {
    const menu = sampleMenu();
    const line = toCartItem(item("Trà đào"), {
      variant: "Trà đào M",
      modifiers: ["Đường 50% đường", "Topping Thạch", "Topping Trân châu"],
      quantity: 3,
      note: "ít đá",
    });
    const [sugar, topping] = menu.modifier_groups;
    Object.assign(sugar?.modifiers[0] ?? {}, { sold_out: true });
    Object.assign(topping?.modifiers[1] ?? {}, { active: false });
    const tea = item("Trà đào", menu);
    const choice = startChoice(tea, line ?? undefined);
    expect(choice).toEqual({ variant: "Trà đào M", modifiers: ["Topping Trân châu"], quantity: 3, note: "ít đá" });
    expect(lacking(tea, choice)).toEqual(["Đường"]);
  });
});

test.each([
  ["1", ""],
  ["99", ""],
  ["0", "Nhập số từ 1 đến 99"],
  ["100", "Nhập số từ 1 đến 99"],
  ["", "Nhập số từ 1 đến 99"],
  ["1.5", "Nhập số từ 1 đến 99"],
])("số lượng %s", (text, message) => {
  expect(checkQuantity(text)).toBe(message);
});
