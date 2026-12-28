import { expect, test } from "vitest";
import { makeShift } from "../fixtures";
import { countRows, describeDifference } from "./shift";

test("chênh lệch nói bằng chữ", () => {
  expect(describeDifference(-20_000)).toEqual({ text: "Thiếu 20.000đ", tone: "danger" });
  expect(describeDifference(5000)).toEqual({ text: "Thừa 5.000đ", tone: "warning" });
  expect(describeDifference(0)).toEqual({ text: "Khớp", tone: "success" });
});

test("mỗi lần đếm có chênh lệch của chính nó, tính từ số đáng có mà server trả về", () => {
  const shift = makeShift({
    status: "COUNTING",
    counted: [0, 620_000, 640_000],
    result: { cash_sales: 120_000, transfer_demo: 0, expected_cash: 640_000, difference: 0 },
  });
  expect(countRows(shift).map(({ number, counted, difference }) => [number, counted, difference])).toEqual([
    [1, 0, -640_000],
    [2, 620_000, -20_000],
    [3, 640_000, 0],
  ]);
});

test("chưa có kết quả thì không lần đếm nào có chênh lệch", () => {
  expect(countRows(makeShift({ counted: [100_000] })).map((c) => c.difference)).toEqual([null]);
});
