import { afterEach, describe, expect, test, vi } from "vitest";
import { failure, offline } from "@/test/server";
import { type Cart } from ".";
import { answer, cancelled, collect, failureOf, filled, item, orders, paid, restart, sale, transfer } from "./fixtures";

afterEach(() => void vi.useRealTimers());

const day = 24 * 60 * 60 * 1000;

/** Lần đầu mất trả lời và có thể còn trên đường, lần gửi lại bị từ chối; các lần sau trả lời bằng `reply`. */
async function refusedOnce(reply: () => Response = () => answer(paid())) {
  const seen = orders((n) => (n === 1 ? offline() : n === 2 ? failure(409, "shift_required") : reply()));
  const app = await filled();
  const key = await app.run((c) => c.begin(sale(c)));
  await app.run((c) => failureOf(c.send()));
  const written: string[] = [];
  app.host.override["Files.Save"] = (name: string, content: string) => {
    written.push(content);
    app.host.files.set(name, content);
  };
  await app.run((c) => failureOf(c.send()));
  delete app.host.override["Files.Save"];
  expect(app.cart()).toMatchObject({ pending: null, locked: null });
  return { app, seen, key, written };
}

/** Khóa mà lần thu với nội dung thứ `i` dùng; không gửi, và không làm quên khóa nào. */
async function reuse(app: Awaited<ReturnType<typeof filled>>, i: number) {
  const key = await app.run((c) => c.begin(sale(c, 50000 + i)));
  await app.run((c) => c.settle(null));
  return key;
}

describe("lần gửi lại bị từ chối trong khi lần đầu có thể đến sau", () => {
  test("thu lại đúng nội dung đó thì dùng khóa cũ, kể cả sau khi mở lại app", async () => {
    const { app, seen, key } = await refusedOnce();
    const again = await restart(app);
    expect(await again.run((c) => c.begin(sale(c)))).toBe(key);
    await again.run((c) => c.send());
    expect(seen[2]).toEqual(seen[0]);
  });

  test("bỏ và nhớ khóa trong cùng một lần ghi", async () => {
    const { written, key } = await refusedOnce();
    expect(written).toHaveLength(1);
    expect(JSON.parse(written[0] ?? "").carts["id-lan"]).toMatchObject({ pending: null, refused: [{ key }] });
  });

  test("dùng lại khóa cũ thì không phải là lần gửi đầu, và bị từ chối nữa thì vẫn nhớ", async () => {
    const { app, key } = await refusedOnce(() => failure(403, "forbidden"));
    await app.run((c) => failureOf(collect(c, sale(c))));
    expect(app.cart().pending?.key).toBe(key);
    orders(() => failure(409, "item_unavailable"));
    await app.run((c) => failureOf(c.send()));
    expect(await app.run((c) => c.begin(sale(c)))).toBe(key);
  });

  test("không ghi được đĩa lúc dùng lại thì vẫn nhớ", async () => {
    const { app, key } = await refusedOnce();
    app.host.override["Files.Save"] = () => Promise.reject(new Error("đầy ổ đĩa"));
    await app.run((c) => failureOf(c.begin(sale(c))));
    delete app.host.override["Files.Save"];
    expect(await app.run((c) => c.begin(sale(c)))).toBe(key);
  });

  test("sửa giỏ rồi sửa lại như cũ thì vẫn nhớ", async () => {
    const { app, key } = await refusedOnce();
    await app.run((c) => c.add(item()));
    await app.run((c) => c.setQuantity(c.lines[0]?.id ?? "", 1));
    expect(await app.run((c) => c.begin(sale(c)))).toBe(key);
  });

  test("bị từ chối ngay lần gửi đầu thì không cần nhớ", async () => {
    orders(() => failure(409, "shift_required"));
    const app = await filled();
    const key = await app.run((c) => c.begin(sale(c)));
    await app.run((c) => failureOf(c.send()));
    expect(await app.run((c) => c.begin(sale(c)))).not.toBe(key);
  });

  test("nội dung khác cũng bị từ chối thì vẫn nhớ, vì chưa bán được gì", async () => {
    const { app, key } = await refusedOnce(() => failure(409, "transfer_disabled"));
    const other = await app.run((c) => c.begin(sale(c, 60000)));
    expect(other).not.toBe(key);
    await app.run((c) => failureOf(c.send()));
    expect(await app.run((c) => c.begin(sale(c)))).toBe(key);
  });

  test("nhiều nội dung bị từ chối ở lần gửi lại thì nhớ hết, tối đa 5, bỏ cái cũ nhất", async () => {
    const { app, key } = await refusedOnce();
    const keys = [key];
    for (let i = 1; i <= 5; i++) {
      orders((n) => (n === 1 ? offline() : failure(409, "shift_required")));
      keys.push(await app.run((c) => c.begin(sale(c, 50000 + i))));
      await app.run((c) => failureOf(c.send()));
      await app.run((c) => failureOf(c.send()));
      // Bị từ chối thêm lần nữa thì không chiếm thêm chỗ.
      await app.run((c) => failureOf(collect(c, sale(c, 50000 + i))));
    }
    for (let i = 1; i <= 5; i++) expect(await reuse(app, i)).toBe(keys[i]);
    expect(await reuse(app, 0)).not.toBe(key);
  });

  test("tra cứu không thấy đơn thì vẫn nhớ, vì lần gửi đầu có thể đến sau", async () => {
    const seen = orders((n) => (n === 1 ? offline() : answer(paid())));
    const app = await filled();
    const key = await app.run((c) => c.begin(sale(c)));
    await app.run((c) => failureOf(c.send()));
    await app.run((c) => c.settle(null));
    const again = await restart(app);
    expect(again.cart().locked).toBeNull();
    await again.run((c) => collect(c, sale(c)));
    expect(seen).toMatchObject([{ key }, { key }]);
    // Khách sau mua giống hệt là một đơn mới.
    await again.run((c) => c.add(item()));
    await again.run((c) => collect(c, sale(c)));
    expect(seen[2]?.body).toBe(seen[0]?.body);
    expect(seen[2]?.key).not.toBe(key);
  });

  test.each<[string, (c: Cart) => unknown]>([
    ["thu xong", (c) => collect(c, sale(c))],
    ["thu xong với nội dung khác", (c) => collect(c, sale(c, 60000))],
    ["tìm thấy đơn, dù đã hủy", (c) => c.begin(transfer(c)).then(() => c.settle(cancelled()))],
    ["giỏ bị xóa", (c) => c.clear()],
    ["giỏ được cất", (c) => c.hold("")],
  ])("%s thì quên, để đơn của khách sau không nhận lại đơn cũ", async (_, work) => {
    const { app, key } = await refusedOnce();
    await app.run(work);
    if (app.cart().lines.length === 0) await app.run((c) => c.add(item()));
    expect(await app.run((c) => c.begin(sale(c)))).not.toBe(key);
  });

  test("quá hạn thì không dùng lại", async () => {
    const { app, key } = await refusedOnce();
    vi.useFakeTimers({ toFake: ["Date"], now: Date.now() + 6.1 * day });
    expect(await app.run((c) => c.begin(sale(c)))).not.toBe(key);
  });
});
