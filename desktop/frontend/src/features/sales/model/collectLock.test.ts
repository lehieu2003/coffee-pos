import { expect, test } from "vitest";
import { collectLock, type Situation } from "./collectLock";

const fine: Situation = {
  cart: { status: "ready", damaged: false, locked: null, order: null, lines: 2 },
  online: true,
  shift: "open",
  problem: false,
  quote: "ready",
  checkout: true,
};
const code = (patch: Partial<Situation>) => collectLock({ ...fine, ...patch })?.code;
const cart = (patch: Partial<Situation["cart"]>) => ({ cart: { ...fine.cart, ...patch } });

test("đủ mọi điều kiện thì không khóa", () => {
  expect(collectLock(fine)).toBeNull();
});

test.each<[string, Partial<Situation>, string]>([
  ["chưa đọc được giỏ", cart({ status: "failed" }), "cart"],
  ["chưa rõ kết quả", cart({ locked: "pending" }), "pending"],
  ["đơn đang chờ", cart({ locked: "order", order: { id: "o", number: "042" } }), "order"],
  ["file giỏ cũ hỏng", cart({ damaged: true }), "damaged"],
  ["giỏ trống", cart({ lines: 0 }), "empty"],
  ["mất mạng", { online: false }, "offline"],
  ["chưa mở ca", { shift: "none" }, "no_shift"],
  ["đang đếm két", { shift: "counting" }, "counting"],
  ["đang đọc ca", { shift: "loading" }, "loading_shift"],
  ["món không bán được", { problem: true }, "line"],
  ["đang báo giá", { quote: "quoting" }, "quoting"],
  ["không báo giá được", { quote: "failed" }, "quote_failed"],
  ["chưa có phần thu tiền", { checkout: false }, "no_checkout"],
])("%s thì khóa và có câu nói lý do", (_, patch, expected) => {
  const lock = collectLock({ ...fine, ...patch });
  expect(lock?.code).toBe(expected);
  expect(lock?.text).not.toBe("");
});

test("không biết ca thì để server quyết định, vì server vẫn kiểm tra ca khi thu", () => {
  expect(code({ shift: "unknown" })).toBeUndefined();
});

test("nhiều lý do cùng lúc thì nói việc phải làm trước", () => {
  expect(code({ ...cart({ locked: "pending" }), online: false, shift: "none" })).toBe("pending");
  expect(code({ online: false, shift: "none", quote: "quoting" })).toBe("offline");
  expect(code({ shift: "none", quote: "quoting" })).toBe("no_shift");
});
