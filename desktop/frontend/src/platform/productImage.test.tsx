import { QueryClientProvider } from "@tanstack/react-query";
import { act, render, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { beforeEach, expect, test, vi } from "vitest";
import { FakeHost, staff } from "@/test/host";
import { at, failure, handle, offline } from "@/test/server";
import { sight } from "@/test/sight";
import { ProductImage } from "./ProductImage";
import { createQueryClient } from "./query";
import { startSession } from "./session";

let asked: string[] = [];
let reply: () => Response;

beforeEach(async () => {
  asked = [];
  reply = () => new HttpResponse(new Uint8Array([0xff, 0xd8, 200]), { headers: { "Content-Type": "image/jpeg" } });
  FakeHost.current.signIn(staff("lan"));
  await startSession();
  handle(
    http.get(at("/v1/product-images/:id"), ({ params }) => {
      asked.push(String(params.id));
      return reply();
    }),
  );
});

function show(id?: string) {
  const client = createQueryClient();
  const ui = (now?: string) => (
    <QueryClientProvider client={client}>
      <ProductImage id={now} />
    </QueryClientProvider>
  );
  const view = render(ui(id));
  return {
    ...view,
    change: (next?: string) => view.rerender(ui(next)),
    img: () => view.container.querySelector("img"),
  };
}

test("chỉ tải khi sắp nhìn thấy, ra khỏi tầm nhìn thì trả bộ nhớ, và quay lại thì không tải lại", async () => {
  sight.visible = false;
  const { img } = show("a");
  await new Promise((resolve) => setTimeout(resolve, 20));
  expect(asked).toEqual([]);
  act(() => sight.set(true));
  await waitFor(() => expect(img()).not.toBeNull());
  expect(img()).toHaveAttribute("alt", "");
  expect(sight.urls.size).toBe(1);
  act(() => sight.set(false));
  expect(img()).toBeNull();
  expect(sight.urls.size).toBe(0);
  act(() => sight.set(true));
  await waitFor(() => expect(img()).not.toBeNull());
  expect(asked).toEqual(["a"]);
});

test("không có ảnh thì không hỏi server; đổi ảnh thì tải ảnh mới; đóng thì trả bộ nhớ", async () => {
  const { img, change, unmount } = show();
  expect(img()).toBeNull();
  change("a");
  await waitFor(() => expect(img()).not.toBeNull());
  change("b");
  await waitFor(() => expect(asked).toEqual(["a", "b"]));
  await waitFor(() => expect(img()).not.toBeNull());
  expect(sight.urls.size).toBe(1);
  unmount();
  expect(sight.urls.size).toBe(0);
});

test("tải lỗi thì vẫn là ô trống và tự thử lại; ảnh không còn thì thôi", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  try {
    reply = offline;
    const { img, change } = show("a");
    await waitFor(() => expect(asked).toHaveLength(1));
    expect(img()).toBeNull();
    await act(() => vi.advanceTimersByTimeAsync(11_000));
    expect(asked.length).toBeGreaterThan(1);

    reply = () => failure(404, "not_found");
    change("b");
    await waitFor(() => expect(asked).toContain("b"));
    await act(() => vi.advanceTimersByTimeAsync(30_000));
    expect(asked.filter((id) => id === "b")).toHaveLength(1);
  } finally {
    vi.useRealTimers();
  }
});
