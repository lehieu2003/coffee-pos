import { expect, test } from "vitest";
import { ApiError, type ErrorCode } from "@/platform/errors";
import { isExpired, isRefused, newPending, type Operation } from "./request";

const now = Date.parse("2026-12-28T08:00:00Z");
const day = 24 * 60 * 60 * 1000;

test("khóa dùng được đến ngày thứ 6, và không dùng khi giờ của máy lùi hơn một ngày", () => {
  const { at } = newPending({ operation: "openShift", shift_id: null, body: { opening_cash: 0 } }, now);
  expect([0, 5.9 * day, 6 * day, -0.5 * day, -1.5 * day].map((later) => isExpired(at, now + later))).toEqual([
    false,
    false,
    true,
    false,
    true,
  ]);
});

const refused = (operation: Operation, code: ErrorCode, status: number, first: boolean) =>
  isRefused(operation, new ApiError(code, "", status), first);

test.each<[Operation, ErrorCode, number]>([
  ["openShift", "shift_already_open", 409],
  ["addCashMovement", "invalid_state", 409],
  ["countShift", "shift_has_pending_orders", 409],
  ["countShift", "invalid_state", 409],
  ["closeShift", "invalid_state", 409],
  ["closeShift", "note_required", 400],
])("%s nhận %s thì chắc chắn chưa ghi, kể cả ở lần gửi lại", (operation, code, status) => {
  expect(refused(operation, code, status, true)).toBe(true);
  expect(refused(operation, code, status, false)).toBe(true);
});

test("lỗi có trước khi tra khóa chỉ chắc chắn ở lần gửi đầu", () => {
  for (const code of ["invalid_request", "forbidden", "not_found", "payload_too_large"] as const) {
    expect(refused("countShift", code, 400, true)).toBe(true);
    expect(refused("countShift", code, 400, false)).toBe(false);
  }
});

test("mất trả lời, 5xx, hết phiên, trùng khóa và mã lạ thì giữ khóa", () => {
  const kept: [ErrorCode, number][] = [
    ["offline", 0],
    ["internal", 500],
    ["unavailable", 503],
    ["invalid_state", 502],
    ["unauthenticated", 401],
    ["idempotency_conflict", 409],
    ["last_manager", 409],
  ];
  for (const [code, status] of kept) expect(refused("closeShift", code, status, true)).toBe(false);
});
