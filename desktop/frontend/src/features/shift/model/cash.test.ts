import { expect, test } from "vitest";
import { cashProblem, cashValue } from "./cash";

test("đọc số tiền như ô giá, kể cả 0đ", () => {
  expect(["500.000", "500k", "0", "1200000đ"].map(cashValue)).toEqual([500_000, 500_000, 0, 1_200_000]);
  expect(["", "abc", "12.34"].map(cashValue)).toEqual([null, null, null]);
});

test("số gõ sai hoặc gõ thiếu ba số 0 thì nói cách sửa", () => {
  expect(cashProblem("500.000")).toBe("");
  expect(cashProblem("0")).toBe("");
  expect(cashProblem("")).toBe("Nhập số tiền từ 0đ đến 100.000.000đ, như 500.000");
  expect(cashProblem("200000000")).toBe("Nhập số tiền từ 0đ đến 100.000.000đ, như 500.000");
  expect(cashProblem("500")).toBe("Số tiền này là 500đ. Nếu là 500 nghìn, hãy nhập 500.000");
});

test("khoản thu chi phải lớn hơn 0đ", () => {
  expect(cashProblem("0", 1)).toBe("Số tiền phải lớn hơn 0đ");
  expect(cashProblem("1.000", 1)).toBe("");
});
