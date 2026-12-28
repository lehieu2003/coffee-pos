import { describe, expect, test } from "vitest";
import { failure } from "@/test/server";
import { type SaleRequest } from ".";
import {
  answer,
  cancel,
  cancelled,
  collect,
  failureOf,
  filled,
  item,
  orders,
  paid,
  pay,
  restart,
  sale,
  waiting,
} from "./fixtures";

describe("đơn chờ thanh toán của giỏ", () => {
  async function withOrder(reply: () => Response) {
    const seen = orders((n) => (n === 1 ? answer(waiting()) : reply()));
    const app = await filled();
    await app.run((c) => collect(c, { operation: "createOrder", body: c.input(35000) }));
    expect(app.cart().locked).toBe("order");
    expect(seen).toHaveLength(1);
    return app;
  }

  test("tạo đơn chưa thu tiền thì giữ món, nhớ đơn và khóa giỏ, kể cả sau khi mở lại app", async () => {
    const again = await restart(await withOrder(() => answer(paid())));
    expect(again.cart()).toMatchObject({
      pending: null,
      order: { id: "o1", number: "042" },
      locked: "order",
      lines: [{ quantity: 1 }],
    });
    expect(await again.run((c) => c.add(item()))).toMatchObject({ code: "order" });
    expect(await again.run((c) => failureOf(c.begin(sale(c))))).toMatchObject({ code: "order" });
  });

  test.each<[string, SaleRequest, () => Response, number]>([
    ["thu tiền xong", pay, () => answer(paid()), 0],
    ["hủy xong", cancel, () => answer(cancelled()), 1],
    ["đã được thu ở máy khác", cancel, () => failure(409, "already_paid"), 0],
    ["đã bị hủy ở máy khác", pay, () => failure(409, "invalid_state"), 1],
  ])("%s: giỏ mở khóa, chỉ còn món khi đơn chưa được trả", async (_, request, reply, left) => {
    const app = await withOrder(reply);
    await app.run((c) => collect(c, request).catch(() => {}));
    expect(app.cart()).toMatchObject({ pending: null, order: null, locked: null });
    expect(app.cart().lines).toHaveLength(left);
  });

  test.each([
    ["shift_required", () => failure(409, "shift_required")],
    ["not_found, vì có thể là sai đường dẫn", () => failure(404, "not_found")],
  ])("lỗi không nói gì về đơn thì đơn còn đó: %s", async (_, reply) => {
    const app = await withOrder(reply);
    await app.run((c) => failureOf(collect(c, pay)));
    expect(app.cart()).toMatchObject({ pending: null, order: { id: "o1" }, locked: "order" });
  });

  test.each([
    ["đã trả ở máy khác", paid(), { order: null, lines: [] }],
    ["đã hủy", cancelled(), { order: null, lines: [{ quantity: 1 }] }],
    ["không có trên server", null, { order: null, lines: [{ quantity: 1 }] }],
    ["vẫn chờ", waiting(), { order: { id: "o1" }, lines: [{ quantity: 1 }] }],
  ])("tra cứu thấy đơn %s thì settle cập nhật giỏ dù không còn khóa", async (_, found, expected) => {
    const app = await withOrder(() => answer(paid()));
    expect(await app.run((c) => c.settle(found))).toBeNull();
    expect(app.cart()).toMatchObject(expected);
  });
});
