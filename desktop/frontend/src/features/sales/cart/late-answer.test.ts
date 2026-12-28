import { act } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import { api } from "@/platform/api";
import { filled, hoa, lan, paid, sale } from "./fixtures";

test("trả lời muộn của khóa cũ không bỏ khóa mới và không xóa giỏ", async () => {
  let answerOld: (value: unknown) => void = () => {};
  const post = vi.spyOn(api, "POST").mockReturnValueOnce(new Promise((resolve) => (answerOld = resolve)) as never);
  const app = await filled();
  await app.run((c) => c.begin(sale(c)));
  const old = app.cart().send();
  await app.run(() => undefined);
  expect(post).toHaveBeenCalledOnce();
  act(() => void app.host.signIn(hoa));
  act(() => void app.host.signIn(lan));
  await app.run((c) => c.settle(null));
  const key = await app.run((c) => c.begin(sale(c, 60000)));
  answerOld({ data: paid(), response: new Response() });
  await app.run(() => old);
  expect(app.cart()).toMatchObject({ pending: { key }, lines: [{ quantity: 1 }] });
});
