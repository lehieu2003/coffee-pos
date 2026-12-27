import { expect, test } from "vitest";
import { fold, matches } from "./search";

test("fold bỏ dấu và hoa thường", () => {
  expect(fold("Cà Phê SỮA Đá")).toBe("ca phe sua da");
  expect(fold("Đặng Dũng".normalize("NFD"))).toBe("dang dung");
});

test.each([
  ["Đặng Dũng", "dang dung", true],
  ["Đặng Dũng", "ĐẶNG", true],
  ["Đặng Dũng", "dũng đặng".normalize("NFD"), true],
  ["Đặng Dũng", "  dung   dang ", true],
  ["Đặng Dũng", "dang lan", false],
  ["Cà phê sữa đá", "da sua", true],
  ["Cà phê sữa đá", "", true],
  ["Cà phê sữa đá", "   ", true],
])("matches(%j, %j)", (text, query, want) => {
  expect(matches(text, query)).toBe(want);
});
