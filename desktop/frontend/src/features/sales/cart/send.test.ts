import { act } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import { FakeHost } from "@/test/host";
import { offline } from "@/test/server";
import { type SaleRequest } from ".";
import {
  answer,
  cancel,
  collect,
  failureOf,
  filled,
  hoa,
  item,
  lan,
  open,
  orders,
  paid,
  pay,
  restart,
  sale,
} from "./fixtures";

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

  test("đổi máy chủ thì không gửi được khóa của máy chủ cũ, dù vẫn là người đó", async () => {
    const seen = orders(() => answer(paid()));
    const app = await filled();
    const old = app.cart();
    await app.run((c) => c.begin(sale(c)));
    act(() => void app.host.set({ server_url: "https://khac.example" }));
    expect(await failureOf(old.send())).toMatchObject({ code: "wrong_staff" });
    expect(seen).toEqual([]);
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
