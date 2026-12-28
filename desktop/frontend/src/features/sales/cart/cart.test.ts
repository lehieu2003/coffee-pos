import { act } from "@testing-library/react";
import { describe, expect, test, vi } from "vitest";
import { FakeHost } from "@/test/host";
import { hasPending, resetCart } from ".";
import { filled, hoa, item, lan, open, restart, sale } from "./fixtures";

const quantities = (cart: { lines: readonly { quantity: number }[] }) => cart.lines.map((l) => l.quantity);

describe("dòng hàng", () => {
  test("món giống hệt thì cộng số lượng, dù chọn tùy chọn khác thứ tự hay gõ dấu khác dạng", async () => {
    const { run, cart } = await open();
    const note = "ít đường";
    await run((c) => c.add(item({ quantity: 2, note })));
    await run((c) => c.add(item({ modifiers: item().modifiers.toReversed(), note: ` ${note.normalize("NFD")} ` })));
    expect(quantities(cart())).toEqual([3]);
  });

  test.each([
    ["size", { variant_id: "v-l" }],
    ["tùy chọn", { modifiers: [] }],
    ["ghi chú", { note: "ít đường" }],
  ])("khác %s thì thành dòng riêng", async (_, patch) => {
    const { run, cart } = await open();
    await run((c) => c.add(item()));
    await run((c) => c.add(item(patch)));
    expect(quantities(cart())).toEqual([1, 1]);
  });

  test("đưa dòng vừa bỏ về đúng chỗ; món đã được thêm lại thì cộng số lượng", async () => {
    const { run, cart } = await open();
    await run((c) => c.add(item()));
    await run((c) => c.add(item({ variant_id: "v-l", quantity: 2 })));
    await run((c) => c.add(item({ note: "nóng" })));
    const before = cart().lines;
    const [, second] = before;
    if (!second) throw new Error("thiếu dòng");
    await run((c) => c.remove(second.id));
    expect(await run((c) => c.restore(second, 1))).toBeNull();
    expect(cart().lines).toEqual(before);
    await run((c) => c.remove(second.id));
    await run((c) => c.add(item({ variant_id: "v-l" })));
    await run((c) => c.restore(second, 1));
    expect(quantities(cart())).toEqual([1, 1, 3]);
  });

  test("hoàn tác dòng cuối cùng thì ghi chú của đơn cũng trở lại", async () => {
    const { run, cart } = await open();
    await run((c) => c.add(item()));
    await run((c) => c.hold("bàn 5"));
    await run((c) => c.resume(c.held[0]?.id ?? ""));
    const [only] = cart().lines;
    if (!only) throw new Error("thiếu dòng");
    await run((c) => c.remove(only.id));
    expect(cart().note).toBe("");
    await run((c) => c.restore(only, 0));
    expect(cart()).toMatchObject({ note: "bàn 5", lines: [only] });
  });

  test("đổi số lượng, thay, bỏ dòng và xóa cả giỏ", async () => {
    const { run, cart } = await open();
    await run((c) => c.add(item()));
    await run((c) => c.add(item({ variant_id: "v-l" })));
    const [first, second] = cart().lines;
    await run((c) => c.setQuantity(first?.id ?? "", 5));
    await run((c) => c.replace(second?.id ?? "", item({ variant_id: "v-l", note: "nóng" })));
    expect(cart().lines).toMatchObject([
      { id: first?.id, quantity: 5 },
      { id: second?.id, note: "nóng" },
    ]);
    await run((c) => c.remove(first?.id ?? ""));
    expect(cart().lines.map((l) => l.id)).toEqual([second?.id]);
    await run((c) => c.clear());
    expect(cart().lines).toEqual([]);
  });

  test("thay thành món giống một dòng khác thì gộp lại", async () => {
    const { run, cart } = await open();
    await run((c) => c.add(item({ quantity: 2 })));
    await run((c) => c.add(item({ note: "nóng", quantity: 3 })));
    await run((c) => c.replace(cart().lines[1]?.id ?? "", item({ quantity: 3 })));
    expect(quantities(cart())).toEqual([5]);
  });

  test("quá 99 ly hoặc quá 50 dòng thì từ chối và giữ nguyên giỏ", async () => {
    const { run, cart } = await open();
    await run((c) => c.add(item({ quantity: 98 })));
    expect(await run((c) => c.add(item({ quantity: 2 })))).toMatchObject({ code: "quantity" });
    const id = cart().lines[0]?.id ?? "";
    for (const wrong of [0, 100, 1.5]) {
      expect(await run((c) => c.setQuantity(id, wrong))).toMatchObject({ code: "quantity" });
    }
    expect(quantities(cart())).toEqual([98]);
    await run((c) => {
      for (let i = 1; i < 50; i++) c.add(item({ variant_id: `v-${i}` }));
    });
    expect(await run((c) => c.add(item({ variant_id: "v-cuoi" })))).toMatchObject({ code: "too_many_lines" });
    expect(cart().lines).toHaveLength(50);
  });

  test("dòng không còn thì báo, không coi như đã xong", async () => {
    const { run, cart } = await open();
    await run((c) => c.add(item()));
    expect(await run((c) => c.setQuantity("x", 2))).toMatchObject({ code: "line_gone" });
    expect(await run((c) => c.replace("x", item({ note: "nóng" })))).toMatchObject({ code: "line_gone" });
    expect(cart().lines).toMatchObject([{ quantity: 1, note: "" }]);
  });

  test("input là nội dung của createOrder, không có giá hay tên", async () => {
    const { run, cart } = await open();
    await run((c) => c.add(item({ quantity: 2, note: "nóng" })));
    expect(cart().input(70000)).toEqual({
      lines: [{ variant_id: "v-m", modifier_ids: ["m-itda", "m-shot"], quantity: 2, note: "nóng" }],
      expected_total: 70000,
    });
  });
});

describe("lưu trên máy", () => {
  test("tắt mở app còn nguyên giỏ", async () => {
    const app = await open();
    await app.run((c) => c.add(item({ quantity: 2, note: "nóng" })));
    const before = app.cart().lines;
    expect(before).toHaveLength(1);
    const again = await restart(app);
    expect(again.cart().lines).toEqual(before);
  });

  test("người khác đăng nhập không thấy, người cũ quay lại thì còn", async () => {
    const app = await open(lan);
    await app.run((c) => c.add(item()));
    const second = await restart(app, hoa);
    expect(second.cart().lines).toEqual([]);
    await second.run((c) => c.add(item({ quantity: 7 })));
    expect(quantities((await restart(second, lan)).cart())).toEqual([1]);
  });

  test("đổi người ngay trong app thì giỏ đổi theo", async () => {
    const { host, run, cart } = await open(lan);
    await run((c) => c.add(item()));
    expect(cart().lines).toHaveLength(1);
    act(() => void host.signIn(hoa));
    expect(cart().lines).toEqual([]);
  });

  test("máy chủ khác thì giỏ khác", async () => {
    const app = await open();
    await app.run((c) => c.add(item()));
    expect(app.cart().lines).toHaveLength(1);
    app.host.set({ server_url: "https://khac.example" });
    expect((await restart(app)).cart().lines).toEqual([]);
  });

  test("bấm liên tiếp ở các lúc khác nhau thì các lần ghi vẫn đúng thứ tự", async () => {
    const app = await open();
    const delays = [40, 20, 5, 0];
    let running = 0;
    let most = 0;
    app.host.override["Files.Save"] = async (name: string, content: string) => {
      most = Math.max(most, ++running);
      await new Promise((resolve) => setTimeout(resolve, delays.shift() ?? 0));
      app.host.files.set(name, content);
      running--;
    };
    for (let i = 0; i < 4; i++) await app.run((c) => c.add(item()));
    await app.run(() => new Promise((resolve) => setTimeout(resolve, 100)));
    expect(most).toBe(1);
    expect(quantities((await restart(app)).cart())).toEqual([4]);
  });

  test("ghi lỗi thì giỏ còn trong bộ nhớ và có trạng thái để báo; thử lại được", async () => {
    const app = await open();
    app.host.override["Files.Save"] = () => Promise.reject(new Error("đầy ổ đĩa"));
    await app.run((c) => c.add(item()));
    expect(app.cart()).toMatchObject({ unsaved: true, lines: [{ quantity: 1 }] });
    delete app.host.override["Files.Save"];
    await app.run((c) => c.retry());
    expect(app.cart().unsaved).toBe(false);
    expect((await restart(app)).cart().lines).toHaveLength(1);
  });

  test.each([
    ["không phải JSON", '{"version":1,'],
    ["sai dạng", '{"version":1,"carts":{"id-lan":{"lines":[{}]}},"held":[]}'],
    ["của bản mới hơn", '{"version":2}'],
  ])("file %s thì bắt đầu giỏ trống và giữ bản hỏng lại", async (_, content) => {
    const app = await open();
    await app.run((c) => c.add(item()));
    const [name = ""] = [...app.host.files.keys()];
    app.host.files.set(name, content);
    const again = await restart(app);
    expect(again.cart()).toMatchObject({ status: "ready", damaged: true, lines: [] });
    const copies = [...again.host.files].filter(([n]) => n !== name);
    expect(copies.map(([, text]) => JSON.parse(text))).toEqual([content]);
    // Đúng tên mà Files nhận.
    expect(copies[0]?.[0]).toMatch(/^[a-z0-9]([a-z0-9._-]{0,98}[a-z0-9])?$/);
  });

  test("cảnh báo file hỏng còn sau khi mở lại app, đến khi thu ngân xác nhận đã đọc", async () => {
    const app = await filled();
    const [name = ""] = [...app.host.files.keys()];
    app.host.files.set(name, "hỏng");
    const second = await restart(await restart(app));
    expect(second.cart().damaged).toBe(true);
    expect(app.host.files.size).toBe(2); // File mới và đúng một bản hỏng.
    await second.run((c) => c.confirmDamaged());
    expect(second.cart().damaged).toBe(false);
    expect((await restart(second)).cart().damaged).toBe(false);
  });

  test.each([
    ["không đọc được file", "Files.Load"],
    ["không giữ được bản hỏng", "Files.Save"],
  ])("%s thì không nhận món và không ghi đè, vì file có thể còn khóa", async (_, method) => {
    const host = FakeHost.current;
    const app = await open();
    await app.run((c) => c.add(item()));
    const [name = ""] = [...host.files.keys()];
    if (method === "Files.Save") host.files.set(name, "hỏng");
    const before = host.files.get(name);
    host.override[method] = () => Promise.reject(new Error("lỗi đĩa"));
    const again = await restart(app);
    expect(again.cart().status).toBe("failed");
    delete host.override[method];
    expect(await again.run((c) => c.add(item()))).toMatchObject({ code: "not_ready" });
    expect(host.files.get(name)).toBe(before);
    await again.run((c) => c.retry());
    expect(again.cart().status).toBe("ready");
  });
});

describe("lưu chờ", () => {
  test("cất rồi lấy lại đủ món và ghi chú, kể cả sau khi mở lại app", async () => {
    const app = await open();
    await app.run((c) => c.add(item({ quantity: 2, note: "nóng" })));
    const { lines } = app.cart();
    expect(await app.run((c) => c.hold("bàn 3"))).toBeNull();
    expect(app.cart().lines).toEqual([]);
    const again = await restart(app);
    const [held] = again.cart().held;
    expect(held).toMatchObject({ note: "bàn 3", lines });
    expect(Date.parse(held?.at ?? "")).not.toBeNaN();
    await again.run((c) => c.resume(held?.id ?? ""));
    expect(again.cart()).toMatchObject({ lines, note: "bàn 3", held: [] });
  });

  test("mọi người dùng máy đều thấy giỏ lưu chờ", async () => {
    const app = await open(lan);
    await app.run((c) => c.add(item()));
    await app.run((c) => c.hold("bàn 3"));
    expect((await restart(app, hoa)).cart().held).toHaveLength(1);
  });

  test("lấy lại khi giỏ đang có món thì giỏ đó được cất, kể cả khi đã đủ 20 giỏ", async () => {
    const { run, cart } = await open();
    for (let i = 1; i <= 20; i++) {
      await run((c) => c.add(item({ quantity: i })));
      await run((c) => c.hold(`giỏ ${i}`));
    }
    await run((c) => c.add(item({ quantity: 50 })));
    expect(await run((c) => c.hold("giỏ 21"))).toMatchObject({ code: "held_full" });
    expect(quantities(cart())).toEqual([50]);
    expect(cart().held).toHaveLength(20);
    const third = cart().held.find((h) => h.note === "giỏ 3");
    expect(await run((c) => c.resume(third?.id ?? ""))).toBeNull();
    expect(quantities(cart())).toEqual([3]);
    expect(cart().held).toHaveLength(20);
    expect(cart().held.map((h) => h.lines[0]?.quantity)).toContain(50);
  });

  test("giỏ trống không cất được; bỏ một giỏ lưu chờ; giỏ không còn thì báo", async () => {
    const { run, cart } = await open();
    expect(await run((c) => c.hold(""))).toMatchObject({ code: "empty" });
    await run((c) => c.add(item()));
    await run((c) => c.hold(""));
    const id = cart().held[0]?.id ?? "";
    await run((c) => c.dropHeld(id));
    expect(cart().held).toEqual([]);
    expect(await run((c) => c.resume(id))).toMatchObject({ code: "held_gone" });
  });
});

describe("hasPending", () => {
  const server = "https://pos.example";

  test("thấy khóa của mọi người trên máy, kể cả khi chưa mở giỏ", async () => {
    const app = await filled();
    expect(await hasPending(server)).toBe(false);
    await app.run((c) => c.begin(sale(c)));
    const other = await restart(app, hoa);
    expect(await hasPending(server)).toBe(true);
    other.unmount();
    resetCart();
    expect(await hasPending(server)).toBe(true);
    expect(await hasPending("https://khac.example")).toBe(false);
  });

  test("tính cả khóa bị từ chối còn hạn, vì đổi máy chủ thì không dùng lại được nó", async () => {
    const app = await filled();
    await app.run((c) => c.begin(sale(c)));
    await app.run((c) => c.settle(null));
    expect(app.cart().pending).toBeNull();
    expect(await hasPending(server)).toBe(true);
    vi.useFakeTimers({ toFake: ["Date"], now: Date.now() + 7 * 24 * 60 * 60 * 1000 });
    expect(await hasPending(server)).toBe(false);
    vi.useRealTimers();
  });

  test.each(["hỏng", null])("không biết chắc thì coi như còn", async (content) => {
    const app = await filled();
    const [name = ""] = [...app.host.files.keys()];
    if (content) app.host.files.set(name, content);
    else app.host.override["Files.Load"] = () => Promise.reject(new Error("lỗi đĩa"));
    app.unmount();
    resetCart();
    expect(await hasPending(server)).toBe(true);
  });
});
