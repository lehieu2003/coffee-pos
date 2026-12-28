import { act } from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";
import { isExpired } from ".";
import { answer, failureOf, filled, lan, orders, paid, restart, sale } from "./fixtures";

afterEach(() => void vi.useRealTimers());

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
