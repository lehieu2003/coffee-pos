import { describe, expect, test } from "vitest";
import { type Cart } from ".";
import { answer, failureOf, filled, item, orders, paid, pay, restart, sale } from "./fixtures";

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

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

  test("send không gửi gì trước khi khóa nằm trên đĩa, và không gửi khi ghi lỗi", async () => {
    const seen = orders(() => answer(paid()));
    const app = await filled();
    let finish = { save: () => {}, fail: () => {} };
    app.host.override["Files.Save"] = () =>
      new Promise<void>((save, reject) => (finish = { save, fail: () => reject(new Error("đầy ổ đĩa")) }));
    const { begin, send } = app.cart();
    const failed = Promise.all([failureOf(begin(sale(app.cart()))), failureOf(send())]);
    await app.run(() => new Promise((resolve) => setTimeout(resolve, 20)));
    expect(seen).toEqual([]);
    finish.fail();
    expect(await app.run(() => failed)).toMatchObject([{ code: "save_failed" }, { code: "save_failed" }]);
    expect(seen).toEqual([]);
  });
});
