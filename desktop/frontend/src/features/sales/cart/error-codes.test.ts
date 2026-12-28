import { HttpResponse } from "msw";
import { describe, expect, test } from "vitest";
import type { ErrorCode } from "@/platform/errors";
import { failure, offline } from "@/test/server";
import { type Cart, type SaleRequest } from ".";
import { answer, cancel, collect, failureOf, filled, orders, paid, pay, restart, sale } from "./fixtures";

describe("mã lỗi của lần gửi", () => {
  const definite: [SaleRequest["operation"], number, ErrorCode, string?][] = [
    ["createOrder", 409, "item_unavailable", "lines[0]"],
    ["createOrder", 409, "total_changed", "expected_total"],
    ["createOrder", 409, "shift_required"],
    ["createOrder", 409, "transfer_disabled"],
    ["payOrder", 409, "already_paid"],
    ["payOrder", 409, "invalid_state"],
    ["payOrder", 409, "shift_required"],
    ["payOrder", 409, "transfer_disabled"],
    ["cancelOrder", 409, "already_paid"],
    ["cancelOrder", 409, "invalid_state"],
  ];
  const requestOf = (c: Cart, operation: SaleRequest["operation"]) =>
    ({ createOrder: sale(c), payOrder: pay, cancelOrder: cancel })[operation];

  test.each(definite)("%s: %i %s thì bỏ khóa, kể cả ở lần gửi lại", async (operation, status, code, field) => {
    orders((n) => (n === 2 ? offline() : failure(status, code, undefined, field)));
    const app = await filled();
    const request = requestOf(app.cart(), operation);
    expect(await app.run((c) => failureOf(collect(c, request)))).toMatchObject({ code, field });
    expect(app.cart()).toMatchObject({ pending: null, lines: [{ quantity: 1 }] });
    await app.run((c) => failureOf(collect(c, request)));
    expect(app.cart().pending).not.toBeNull();
    expect(await app.run((c) => failureOf(c.send()))).toMatchObject({ code });
    expect(app.cart().pending).toBeNull();
  });

  // Server có thể trả các lỗi này trước khi tra khóa, nên ở lần gửi lại chúng không nói gì về lần gửi trước.
  test.each<[SaleRequest["operation"], number, ErrorCode, string?]>([
    ["createOrder", 403, "forbidden"],
    ["createOrder", 413, "payload_too_large"],
    ["createOrder", 400, "invalid_request"],
    ["createOrder", 400, "invalid_request", "lines[0].note"],
    ["payOrder", 400, "invalid_request", "tendered"],
    ["payOrder", 404, "not_found"],
    ["cancelOrder", 400, "invalid_request", "reason"],
    ["cancelOrder", 404, "not_found"],
  ])("%s: %i %s chỉ bỏ khóa ở lần gửi đầu, field %s", async (operation, status, code, field) => {
    orders((n) => (n === 2 ? offline() : failure(status, code, undefined, field)));
    const app = await filled();
    const request = requestOf(app.cart(), operation);
    await app.run((c) => failureOf(collect(c, request)));
    expect(app.cart().pending).toBeNull();
    const key = await app.run((c) => c.begin(request));
    await app.run((c) => failureOf(c.send()));
    await app.run((c) => failureOf(c.send()));
    expect(app.cart().pending?.key).toBe(key);
    // Lối ra khi server cứ trả lỗi này: tra cứu rồi settle.
    expect(await app.run((c) => c.settle(null))).toBeNull();
    expect(app.cart()).toMatchObject({ locked: null, lines: [{ quantity: 1 }] });
  });

  test("mở lại app thì lần gửi tiếp theo không được coi là lần đầu", async () => {
    orders(() => failure(403, "forbidden"));
    const app = await filled();
    const key = await app.run((c) => c.begin(sale(c)));
    const again = await restart(app);
    await again.run((c) => failureOf(c.send()));
    expect(again.cart().pending?.key).toBe(key);
  });

  test.each<[string, () => Response]>([
    ["mất mạng", offline],
    ["đứt kết nối", () => HttpResponse.error()],
    ["500 internal", () => failure(500, "internal")],
    ["501 not_implemented", () => failure(501, "not_implemented")],
    ["502 internal", () => failure(502, "internal")],
    ["503 unavailable", () => failure(503, "unavailable")],
    ["mã nghiệp vụ kèm 5xx", () => failure(500, "shift_required")],
    ["409 idempotency_conflict", () => failure(409, "idempotency_conflict")],
    ["409 session_changed", () => failure(409, "session_changed")],
    ["429 too_many_attempts", () => failure(429, "too_many_attempts")],
    ["mã không có trong hợp đồng", () => failure(409, "ma_moi" as ErrorCode)],
    ["mã của operation khác", () => failure(409, "already_paid")],
    ["trang lỗi không phải JSON", () => new HttpResponse("<html>", { status: 404 })],
    ["200 không có đơn", () => answer({})],
  ])("%s thì giữ khóa, giữ giỏ, và gửi lại bằng đúng khóa đó", async (_, reply) => {
    const seen = orders((n) => (n === 1 ? reply() : answer(paid())));
    const app = await filled();
    const key = await app.run((c) => c.begin(sale(c)));
    await app.run((c) => failureOf(c.send()));
    const again = await restart(app);
    expect(again.cart()).toMatchObject({ pending: { key }, locked: "pending", lines: [{ quantity: 1 }] });
    expect(await again.run((c) => c.begin(sale(c)))).toBe(key);
    await again.run((c) => c.send());
    expect(seen).toHaveLength(2);
    expect(seen[1]).toEqual(seen[0]);
  });
});
