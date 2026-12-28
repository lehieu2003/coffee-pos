import { describe, expect, test } from "vitest";
import { failure, offline } from "@/test/server";
import {
  answer,
  cancel,
  cancelled,
  collect,
  failureOf,
  filled,
  hoa,
  orders,
  paid,
  pay,
  restart,
  sale,
  transfer,
  waiting,
} from "./fixtures";

describe("settle", () => {
  const kept = { pending: null, order: null, locked: null, lines: [{ quantity: 1 }] };
  const sold = { pending: null, order: null, locked: null, lines: [] };
  const awaiting = { pending: null, order: { id: "o1", number: "042" }, locked: "order", lines: [{ quantity: 1 }] };

  test.each([
    ["đã trả", sale, paid(), sold],
    ["đang chờ thu", transfer, waiting(), awaiting],
    ["đã hủy", transfer, cancelled(), kept],
    ["không có", sale, null, kept],
  ])("createOrder, thu ngân thấy đơn %s", async (_, request, found, expected) => {
    orders(() => failure(409, "idempotency_conflict"));
    const app = await filled();
    await app.run((c) => failureOf(collect(c, request(c))));
    expect(await app.run((c) => c.settle(found))).toBeNull();
    expect((await restart(app)).cart()).toMatchObject(expected);
  });

  test.each([
    ["payOrder", "đã trả", pay, paid(), sold],
    ["payOrder", "còn chờ", pay, waiting(), awaiting],
    ["payOrder", "đã hủy", pay, cancelled(), kept],
    ["payOrder", "không có", pay, null, kept],
    ["cancelOrder", "đã hủy", cancel, cancelled(), kept],
    ["cancelOrder", "còn chờ", cancel, waiting(), awaiting],
    ["cancelOrder", "đã trả", cancel, paid(), sold],
  ])("%s, thu ngân thấy đơn %s", async (_, __, request, found, expected) => {
    orders((n) => (n === 1 ? answer(waiting()) : offline()));
    const app = await filled();
    await app.run((c) => collect(c, transfer(c)));
    await app.run((c) => failureOf(collect(c, request)));
    expect(await app.run((c) => c.settle(found))).toBeNull();
    expect(app.cart()).toMatchObject(expected);
  });

  test("đơn khác thì từ chối và giữ khóa", async () => {
    orders(offline);
    const app = await filled();
    await app.run((c) => failureOf(collect(c, sale(c))));
    expect(await app.run((c) => c.settle({ ...paid(), total: 1000 }))).toMatchObject({ code: "wrong_order" });
    expect(app.cart().pending).not.toBeNull();
    const other = await restart(app, hoa);
    await other.run((c) => failureOf(collect(c, pay)));
    expect(await other.run((c) => c.settle(paid("o2")))).toMatchObject({ code: "wrong_order" });
    expect(other.cart().pending).not.toBeNull();
  });

  // Đơn được tạo kèm thanh toán thì đã trả ngay, và đơn đã trả không bao giờ bị hủy.
  test.each([
    ["đang chờ", waiting()],
    ["đã hủy", cancelled()],
  ])("đã gửi kèm thanh toán thì đơn %s có cùng tổng là của khách khác", async (_, found) => {
    orders(offline);
    const app = await filled();
    await app.run((c) => failureOf(collect(c, sale(c))));
    expect(await app.run((c) => c.settle(found))).toMatchObject({ code: "wrong_order" });
    expect(app.cart()).toMatchObject({ order: null, locked: "pending" });
  });

  test("đơn chuyển khoản đã được thu ở máy khác thì vẫn nhận", async () => {
    orders(offline);
    const app = await filled();
    await app.run((c) => failureOf(collect(c, transfer(c))));
    expect(await app.run((c) => c.settle(paid()))).toBeNull();
    expect(app.cart()).toMatchObject(sold);
  });

  test("không bỏ được khóa trong lúc đang gửi", async () => {
    orders(() => answer(paid()));
    const app = await filled();
    await app.run((c) => c.begin(sale(c)));
    const sent = app.cart().send();
    expect(app.cart().settle(null)).toMatchObject({ code: "sending" });
    await app.run(() => sent);
  });
});
