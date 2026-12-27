import { act } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import type { ErrorCode } from "@/lib/api";
import { FakeHost } from "@/test/host";
import { at, failure, handle, offline } from "@/test/server";
import { isExpired, resetCart, type Cart, type SaleRequest } from ".";
import { cancelled, cash, failureOf, hoa, item, lan, open, paid, restart, waiting } from "./fixtures";

beforeEach(resetCart);
afterEach(() => void vi.useRealTimers());

interface Seen {
  path: string;
  key: string | null;
  body: string;
}

/** Ghi lại mọi yêu cầu ghi về đơn, và trả lời lần thứ n bằng `reply(n)`. */
function orders(reply: (n: number) => Response | Promise<Response>): Seen[] {
  const seen: Seen[] = [];
  handle(
    http.post(at("/v1/orders*"), async ({ request }) => {
      const body = await request.text();
      seen.push({ path: new URL(request.url).pathname, key: request.headers.get("Idempotency-Key"), body });
      return reply(seen.length);
    }),
  );
  return seen;
}

const answer = (order: object) => HttpResponse.json(order);
const sale = (c: Cart, tendered = 50000): SaleRequest => ({
  operation: "createOrder",
  body: { ...c.input(35000), payment: { ...cash, tendered } },
});
const pay: SaleRequest = { operation: "payOrder", order_id: "o1", body: { method: "transfer" } };
const cancel: SaleRequest = { operation: "cancelOrder", order_id: "o1", body: { reason: "Quay lại sửa" } };
const collect = async (c: Cart, request: SaleRequest) => {
  await c.begin(request);
  return c.send();
};

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

async function filled() {
  const app = await open();
  await app.run((c) => c.add(item()));
  return app;
}

describe("begin", () => {
  test("ghi khóa và nguyên văn nội dung xuống đĩa xong mới trả về", async () => {
    const app = await filled();
    let release = () => {};
    const { files, override } = app.host;
    override["Files.Save"] = async (name: string, content: string) => {
      await new Promise<void>((resolve) => (release = resolve));
      files.set(name, content);
    };
    let key: string | undefined;
    const request = sale(app.cart());
    const begun = app.cart().begin(request);
    void begun.then((k) => (key = k));
    await app.run(() => undefined);
    expect(key).toBeUndefined();
    release();
    await app.run(() => begun);
    expect(key).toMatch(uuid);
    delete override["Files.Save"];
    expect((await restart(app)).cart().pending).toMatchObject({
      key,
      operation: "createOrder",
      body: JSON.stringify(request.body),
    });
  });

  test("gọi lại với cùng nội dung thì trả khóa cũ, cả khi bấm hai lần liền", async () => {
    const app = await filled();
    const keys = await app.run((c) => Promise.all([c.begin(sale(c)), c.begin(sale(c))]));
    keys.push(await app.run((c) => c.begin(sale(c))));
    const again = await restart(app);
    keys.push(await again.run((c) => c.begin(sale(c))));
    expect(keys[0]).toMatch(uuid);
    expect(new Set(keys).size).toBe(1);
  });

  test("đang có khóa mà nội dung khác thì từ chối và giữ khóa cũ", async () => {
    const app = await filled();
    const key = await app.run((c) => c.begin(sale(c)));
    for (const other of [sale(app.cart(), 60000), pay]) {
      expect(await app.run((c) => failureOf(c.begin(other)))).toMatchObject({ code: "pending" });
    }
    expect(app.cart().pending?.key).toBe(key);
  });

  test("không ghi được đĩa thì báo lỗi, không gửi gì, và không còn khóa", async () => {
    const seen = orders(() => answer(paid()));
    const app = await filled();
    app.host.override["Files.Save"] = () => Promise.reject(new Error("đầy ổ đĩa"));
    const both = await app.run((c) => Promise.all([failureOf(c.begin(sale(c))), failureOf(c.begin(sale(c)))]));
    expect(both).toMatchObject([{ code: "save_failed" }, { code: "save_failed" }]);
    expect(await app.run((c) => failureOf(c.send()))).toMatchObject({ code: "nothing_pending" });
    expect(app.cart()).toMatchObject({ pending: null, lines: [{ quantity: 1 }] });
    expect(seen).toEqual([]);
    delete app.host.override["Files.Save"];
    await app.run((c) => c.add(item()));
    expect((await restart(app)).cart().pending).toBeNull();
  });

  test("món gửi đi phải đúng là món trong giỏ", async () => {
    const app = await filled();
    const old = sale(app.cart());
    await app.run((c) => c.add(item({ note: "nóng" })));
    expect(await app.run((c) => failureOf(c.begin(old)))).toMatchObject({ code: "changed" });
    await app.run((c) => c.clear());
    expect(await app.run((c) => failureOf(c.begin(sale(c))))).toMatchObject({ code: "empty" });
  });

  test("đang có khóa thì không đổi, không cất và không thay được giỏ", async () => {
    const app = await filled();
    await app.run((c) => c.hold(""));
    await app.run((c) => c.add(item({ quantity: 2 })));
    await app.run((c) => c.begin(sale(c)));
    const before = app.cart();
    const id = before.lines[0]?.id ?? "";
    const attempts: ((c: Cart) => unknown)[] = [
      (c) => c.add(item()),
      (c) => c.setQuantity(id, 3),
      (c) => c.replace(id, item()),
      (c) => c.remove(id),
      (c) => c.clear(),
      (c) => c.hold(""),
      (c) => c.resume(c.held[0]?.id ?? ""),
    ];
    for (const attempt of attempts) expect(await app.run(attempt)).toMatchObject({ code: "pending" });
    expect(app.cart()).toMatchObject({ locked: "pending", lines: before.lines, held: before.held });
  });
});

describe("send", () => {
  test("gửi đúng khóa và đúng từng byte đã lưu, kể cả sau khi mở lại app", async () => {
    const seen = orders((n) => (n === 1 ? offline() : answer(paid())));
    const app = await open();
    const reason = "Khách đổi ý ".normalize("NFD") + "\u2028\ud83d";
    const request: SaleRequest = { ...cancel, body: { reason } } as SaleRequest;
    const key = await app.run((c) => c.begin(request));
    expect(await app.run((c) => failureOf(c.send()))).toMatchObject({ code: "offline" });
    const again = await restart(app);
    await again.run((c) => c.send());
    const expected = { path: "/v1/orders/o1/cancel", key, body: JSON.stringify({ reason }) };
    expect(seen).toEqual([expected, expected]);
  });

  test.each<[string, SaleRequest, string]>([
    ["payOrder", pay, "/v1/orders/o1/payment"],
    ["cancelOrder", cancel, "/v1/orders/o1/cancel"],
  ])("%s dùng được với đơn không đến từ giỏ, và không đụng đến giỏ", async (_, request, path) => {
    const seen = orders(() => answer(paid()));
    const app = await filled();
    expect(await app.run((c) => collect(c, request))).toMatchObject({ id: "o1" });
    expect(seen).toMatchObject([{ path, body: JSON.stringify(request.body) }]);
    expect(app.cart()).toMatchObject({ pending: null, lines: [{ quantity: 1 }] });
  });

  test("bấm hai lần chỉ gửi một lần", async () => {
    const seen = orders(() => answer(paid()));
    const app = await filled();
    const both = await app.run(async (c) => {
      await c.begin(sale(c));
      return Promise.all([c.send(), c.send()]);
    });
    expect(both).toMatchObject([{ id: "o1" }, { id: "o1" }]);
    expect(seen).toHaveLength(1);
  });

  test("thu tiền xong thì khóa và giỏ mất trong cùng một lần ghi", async () => {
    orders(() => answer(paid()));
    const app = await filled();
    await app.run((c) => c.begin(sale(c)));
    const written: string[] = [];
    app.host.override["Files.Save"] = (_: string, content: string) => void written.push(content);
    await app.run((c) => c.send());
    expect(app.cart()).toMatchObject({ pending: null, lines: [], locked: null });
    expect(written.map((text) => JSON.parse(text).carts["id-lan"])).toEqual([undefined]);
  });

  test("thu xong mà không ghi được đĩa thì vẫn trả đơn; mở lại app gửi cùng khóa", async () => {
    const seen = orders(() => answer(paid()));
    const app = await filled();
    await app.run((c) => c.begin(sale(c)));
    app.host.override["Files.Save"] = () => Promise.reject(new Error("đầy ổ đĩa"));
    expect(await app.run((c) => c.send())).toMatchObject({ id: "o1" });
    expect(app.cart()).toMatchObject({ pending: null, unsaved: true });
    delete app.host.override["Files.Save"];
    const again = await restart(app);
    await again.run((c) => c.send());
    expect(seen[1]).toEqual(seen[0]);
  });

  const definite: [SaleRequest["operation"], number, ErrorCode, string?][] = [
    ["createOrder", 409, "item_unavailable", "lines[0]"],
    ["createOrder", 409, "total_changed", "expected_total"],
    ["createOrder", 409, "shift_required"],
    ["createOrder", 409, "transfer_disabled"],
    ["createOrder", 400, "invalid_request", "payment.tendered"],
    ["payOrder", 409, "already_paid"],
    ["payOrder", 409, "invalid_state"],
    ["payOrder", 409, "shift_required"],
    ["payOrder", 409, "transfer_disabled"],
    ["payOrder", 404, "not_found"],
    ["payOrder", 400, "invalid_request", "tendered"],
    ["cancelOrder", 409, "already_paid"],
    ["cancelOrder", 409, "invalid_state"],
    ["cancelOrder", 404, "not_found"],
    ["cancelOrder", 400, "invalid_request", "reason"],
  ];
  const requestOf = (c: Cart, operation: SaleRequest["operation"]) =>
    ({ createOrder: sale(c), payOrder: pay, cancelOrder: cancel })[operation];

  test.each(definite)(
    "%s: %i %s là chắc chắn chưa ghi, kể cả sau lần chưa rõ",
    async (operation, status, code, field) => {
      orders((n) => (n === 2 ? offline() : failure(status, code, undefined, field)));
      const app = await filled();
      const request = requestOf(app.cart(), operation);
      expect(await app.run((c) => failureOf(collect(c, request)))).toMatchObject({ code, field });
      expect(app.cart()).toMatchObject({ pending: null, lines: [{ quantity: 1 }] });
      await app.run((c) => failureOf(collect(c, request)));
      expect(app.cart().pending).not.toBeNull();
      expect(await app.run((c) => failureOf(c.send()))).toMatchObject({ code });
      expect(app.cart().pending).toBeNull();
    },
  );

  // Server trả các lỗi này trước khi tra khóa, nên chúng không nói gì về lần gửi trước.
  test.each<[number, ErrorCode]>([
    [403, "forbidden"],
    [413, "payload_too_large"],
    [400, "invalid_request"],
  ])("%i %s chỉ chắc chắn ở lần gửi đầu", async (status, code) => {
    orders((n) => (n === 2 ? offline() : failure(status, code)));
    const app = await filled();
    await app.run((c) => failureOf(collect(c, sale(c))));
    expect(app.cart().pending).toBeNull();
    const key = await app.run((c) => c.begin(sale(c)));
    await app.run((c) => failureOf(c.send()));
    await app.run((c) => failureOf(c.send()));
    expect(app.cart().pending?.key).toBe(key);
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

  test("401 thì giữ khóa trong lúc chờ đăng nhập lại, rồi gửi lại đúng nội dung", async () => {
    const seen = orders(() => answer(paid()));
    const app = await filled();
    const key = await app.run((c) => c.begin(sale(c)));
    act(() => app.host.expire());
    const sent = app.cart().send();
    await app.run(() => undefined);
    expect(app.cart().pending?.key).toBe(key);
    act(() => void app.host.signIn(lan));
    expect(await app.run(() => sent)).toMatchObject({ id: "o1" });
    expect(seen).toMatchObject([{ key }]);
  });

  test("người khác đăng nhập: không gửi được khóa của người trước, và khóa còn nguyên khi người trước quay lại", async () => {
    const seen = orders((n) => (n === 1 ? offline() : answer(paid())));
    const app = await filled();
    const lansCart = app.cart();
    const key = await app.run((c) => c.begin(sale(c)));
    await app.run((c) => failureOf(c.send()));
    act(() => void app.host.signIn(hoa));
    expect(app.cart()).toMatchObject({ pending: null, lines: [] });
    expect(await failureOf(lansCart.send())).toMatchObject({ code: "wrong_staff" });
    await app.run((c) => c.add(item({ quantity: 9 })));
    expect(await failureOf(app.cart().send())).toMatchObject({ code: "nothing_pending" });
    expect(seen).toHaveLength(1);
    act(() => void app.host.signIn(lan));
    expect(app.cart().pending?.key).toBe(key);
    await app.run((c) => c.send());
    expect(seen[1]).toEqual(seen[0]);
  });

  test("lần gửi bị bỏ vì đổi người thì người đó quay lại vẫn gửi lại được", async () => {
    let release = () => {};
    const gate = new Promise<void>((resolve) => (release = resolve));
    const seen = orders(async (n) => {
      if (n === 1) await gate;
      return answer(paid());
    });
    const app = await filled();
    await app.run((c) => c.begin(sale(c)));
    void app.cart().send();
    await app.run(() => new Promise((resolve) => setTimeout(resolve, 20)));
    act(() => void app.host.signIn(hoa));
    release();
    await app.run(() => new Promise((resolve) => setTimeout(resolve, 20)));
    act(() => void app.host.signIn(lan));
    expect(app.cart().pending).not.toBeNull();
    expect(await app.run((c) => c.send())).toMatchObject({ id: "o1" });
    expect(seen[1]).toEqual(seen[0]);
  });
});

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
    ["không còn trên server", pay, () => failure(404, "not_found"), 1],
  ])("%s: giỏ mở khóa, chỉ còn món khi đơn chưa được trả", async (_, request, reply, left) => {
    const app = await withOrder(reply);
    await app.run((c) => collect(c, request).catch(() => {}));
    expect(app.cart()).toMatchObject({ pending: null, order: null, locked: null });
    expect(app.cart().lines).toHaveLength(left);
  });

  test("lỗi không nói gì về đơn thì đơn còn đó", async () => {
    const app = await withOrder(() => failure(409, "shift_required"));
    await app.run((c) => failureOf(collect(c, pay)));
    expect(app.cart()).toMatchObject({ pending: null, order: { id: "o1" }, locked: "order" });
  });
});

describe("khóa quá hạn", () => {
  const day = 24 * 60 * 60 * 1000;

  test.each([
    ["còn hạn", 5.9, false],
    ["gần 7 ngày, chừa một ngày cho đồng hồ sai", 6.1, true],
    ["đồng hồ bị vặn lùi hơn một ngày", -1.1, true],
    ["đồng hồ được chỉnh lùi một chút", -0.1, false],
  ])("%s", async (_, days, expired) => {
    const seen = orders(() => answer(paid()));
    const app = await filled();
    const key = await app.run((c) => c.begin(sale(c)));
    vi.useFakeTimers({ toFake: ["Date"], now: Date.now() + days * day });
    const again = await restart(app);
    const { pending } = again.cart();
    expect(pending && isExpired(pending)).toBe(expired);
    if (!expired) return;
    expect(await again.run((c) => c.begin(sale(c)))).toBe(key);
    expect(await again.run((c) => failureOf(c.send()))).toMatchObject({ code: "expired" });
    expect(seen).toEqual([]);
    expect(again.cart().pending?.key).toBe(key);
  });

  test("đăng nhập lại sau khi khóa đã hết hạn thì yêu cầu đang chờ không được gửi", async () => {
    const seen = orders(() => answer(paid()));
    const app = await filled();
    await app.run((c) => c.begin(sale(c)));
    act(() => app.host.expire());
    const failed = failureOf(app.cart().send());
    await app.run(() => undefined);
    vi.useFakeTimers({ toFake: ["Date"], now: Date.now() + 8 * day });
    act(() => void app.host.signIn(lan));
    expect(await app.run(() => failed)).toMatchObject({ code: "expired" });
    expect(seen).toEqual([]);
    expect(app.cart().pending).not.toBeNull();
  });
});

describe("settle", () => {
  test.each([
    ["đã ghi thì bỏ cả giỏ", true, 0],
    ["chưa ghi thì giữ giỏ để thu lại", false, 1],
  ])("%s", async (_, done, left) => {
    orders(() => failure(409, "idempotency_conflict"));
    const app = await filled();
    await app.run((c) => failureOf(collect(c, sale(c))));
    expect(await app.run((c) => c.settle(done))).toBeNull();
    const again = await restart(app);
    expect(again.cart()).toMatchObject({ pending: null, locked: null });
    expect(again.cart().lines).toHaveLength(left);
  });

  test("không bỏ được khóa trong lúc đang gửi", async () => {
    orders(() => answer(paid()));
    const app = await filled();
    await app.run((c) => c.begin(sale(c)));
    const sent = app.cart().send();
    expect(app.cart().settle(false)).toMatchObject({ code: "sending" });
    await app.run(() => sent);
  });
});

test("khóa không nằm trong dữ liệu của người khác trên đĩa", async () => {
  orders(offline);
  const app = await filled();
  await app.run((c) => failureOf(collect(c, sale(c))));
  const other = await restart(app, hoa);
  await other.run((c) => c.add(item()));
  const [content = ""] = [...FakeHost.current.files.values()];
  const { carts } = JSON.parse(content);
  expect(carts["id-lan"].pending).not.toBeNull();
  expect(carts["id-hoa"].pending).toBeNull();
});
