import { expect, test } from "vitest";
import type { Schemas } from "@/platform/api";
import { failedLine, type PricedLine, priceOf, remember } from "./quote";

const input = (variant_id: string, quantity = 1): Schemas["OrderLineInput"] => ({
  variant_id,
  quantity,
  modifier_ids: [],
  note: "",
});
const priced = (variant: string, unit_price: number, quantity = 1): PricedLine => ({
  input: input(variant, quantity),
  unit_price,
  total: unit_price * quantity,
});

test("dòng chưa đổi thì giữ tiền của báo giá trước, dòng vừa đổi thì chưa có tiền", () => {
  const lines = [priced("a", 1000), priced("b", 2000, 2)];
  expect(priceOf(lines, input("b", 2))?.total).toBe(4000);
  expect(priceOf(lines, input("b", 3))).toBeUndefined();
});

test("nhớ giá thu ngân đã thấy, để biết dòng nào vừa đổi giá", () => {
  const seen = new Map<string, number>();
  expect(remember(seen, [priced("a", 35_000)])).toEqual([priced("a", 35_000)]);
  // Đổi số lượng không phải là đổi giá.
  expect(remember(seen, [priced("a", 35_000, 3)])[0]?.before).toBeUndefined();
  expect(remember(seen, [priced("a", 39_000, 3), priced("b", 5000)]).map((l) => l.before)).toEqual([35_000, undefined]);
  // Còn nhắc cho đến khi bán xong.
  expect(remember(seen, [priced("a", 39_000)])[0]?.before).toBe(35_000);
});

test.each([
  ["lines[1]", 1],
  ["lines[12].modifier_ids", 12],
  ["expected_total", null],
  [undefined, null],
])("lỗi có field %s là của dòng %s", (field, line) => {
  expect(failedLine(field)).toBe(line);
});
