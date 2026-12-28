import { describe, expect, test } from "vitest";
import { sampleMenu } from "../fixtures";
import { buildCatalog, needsChoice, only, search, shortCode } from "./catalog";

const catalog = () => buildCatalog(sampleMenu().shown(false));
const names = (query: string, category: string | null = null) =>
  search(catalog(), { category, query }).map((i) => i.product.name);

test.each([
  ["Cà phê sữa đá", "CPSD"],
  ["  Đá   xay ", "DX"],
  ["7 Up (lon)", "7UL"],
  ["Ươ\u0301t", "U"],
])("mã tắt của %s là %s", (name, code) => {
  expect(shortCode(name)).toBe(code);
});

describe("tìm món", () => {
  test("theo tên không dấu, theo mã tắt, và không kể danh mục đang chọn", () => {
    expect(names("cpsd")).toEqual(["Cà phê sữa đá"]);
    expect(names("CPS")).toEqual(["Cà phê sữa đá"]);
    expect(names("dao tra", "Cà phê")).toEqual(["Trà đào"]);
    expect(names("khong co")).toEqual([]);
  });

  test("hai món trùng mã thì cả hai cùng hiện", () => {
    expect(names("td")).toEqual(["Trà đào", "Trà đá"]);
  });

  test("ô tìm trống thì theo danh mục; danh mục không còn thì hiện mọi món", () => {
    expect(names("", "Trà")).toEqual(["Trà đào", "Trà đá"]);
    expect(names(" ", "đã xóa")).toHaveLength(5);
  });

  test("Enter chỉ chọn khi còn đúng một món, hoặc một món đúng cả mã", () => {
    const pick = (query: string) => {
      const items = search(catalog(), { category: null, query });
      return only(items, query)?.product.name;
    };
    expect(pick("latte")).toBe("Latte");
    expect(pick("td")).toBeUndefined();
    const menu = sampleMenu();
    menu.product("Trà đá xay", "Trà", { M: 1000 });
    menu.product("Cà phê sữa đá xay", "Trà", { M: 1000 });
    const items = search(buildCatalog(menu.shown(false)), { category: null, query: "cpsd" });
    expect(items).toHaveLength(2);
    expect(only(items, "cpsd")?.product.name).toBe("Cà phê sữa đá");
  });
});

test("chỉ món nhiều size hoặc có nhóm bắt buộc mới phải hỏi", () => {
  const asking = search(catalog(), { category: null, query: "" }).filter(needsChoice);
  expect(asking.map((i) => i.product.name)).toEqual(["Latte", "Trà đào"]);
});

test("món không còn size nào thì không hiện, vì không bán được", () => {
  const menu = sampleMenu();
  for (const v of menu.products[1]?.variants ?? []) v.active = false;
  expect(search(buildCatalog(menu.shown(false)), { category: null, query: "latte" })).toEqual([]);
});
