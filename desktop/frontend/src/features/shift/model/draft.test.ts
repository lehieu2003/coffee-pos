import { expect, test } from "vitest";
import { denominations, emptyDraft, isBlank, noteCount, tally } from "./draft";

const draft = emptyDraft("ca-1");

test("cộng theo mệnh giá, ô trống là 0 tờ", () => {
  const notes = { 500_000: "1", 20_000: "7", 500: "2" };
  expect(tally({ ...draft, notes })).toBe(641_000);
  expect(denominations[0]).toBe(500_000);
  expect(denominations.at(-1)).toBe(500);
});

test("chưa nhập gì hoặc có ô sai thì chưa có tổng; 0 tờ là đã đếm", () => {
  expect(tally(draft)).toBeNull();
  expect(tally({ ...draft, notes: { 1000: "" } })).toBeNull();
  expect(tally({ ...draft, notes: { 1000: "2", 2000: "x" } })).toBeNull();
  expect(tally({ ...draft, notes: { 1000: "0" } })).toBe(0);
});

test("chỉ cách đếm đang mở được tính, cách kia còn nguyên", () => {
  const both = { ...draft, notes: { 1000: "5" }, total: "7.000" };
  expect(tally(both)).toBe(5000);
  expect(tally({ ...both, by: "total" })).toBe(7000);
  expect(isBlank(both)).toBe(false);
  expect(isBlank({ ...draft, notes: { 1000: "" } })).toBe(true);
});

test("số tờ là số nguyên không âm", () => {
  expect(["", " 12 ", "007", "1.5", "-1", "1000000"].map(noteCount)).toEqual([0, 12, 7, null, null, null]);
});
