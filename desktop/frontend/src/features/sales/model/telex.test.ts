import { expect, test } from "vitest";
import { telexKeys } from "./telex";

test.each([
  ["cpđ", "CPDD"],
  ["đ", "DD"],
  // Bộ gõ nhận phím dấu cả khi nó đến sau vài chữ khác.
  ["đc", "DCD"],
  ["é", "ES"],
  ["áo", "AOS"],
  ["ấ", "AAS"],
  ["ơ", "OW"],
  ["ư", "W"],
  ["ư", "UW"],
])("%s có thể do gõ %s", (text, keys) => {
  expect(telexKeys(text)).toContain(keys);
});

test("chữ không dấu thì không có cách gõ khác, và cả câu có dấu thì không phải mã tắt", () => {
  expect(telexKeys("cpsd")).toEqual([]);
  expect(telexKeys("cà phê sữa đá")).toEqual([]);
});
