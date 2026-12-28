import { ReceiptIcon } from "@phosphor-icons/react/dist/csr/Receipt";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { act, screen as page } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { useState } from "react";
import { describe, expect, test } from "vitest";
import { staff } from "@/test/host";
import { renderScreen } from "@/test/render";
import { at, failure, handle, offline } from "@/test/server";
import { api, ok } from "./api";
import { useChanges } from "./changes";
import type { Screen } from "./screen";

const settle = () => act(() => new Promise((resolve) => setTimeout(resolve, 50)));

/** Màn có ô ghi chú, cùng hai truy vấn của hai nhóm dữ liệu khác nhau. */
function View() {
  const [note, setNote] = useState("");
  useChanges({ menu: ["menu"], settings: ["settings"] });
  const menu = useQuery({ queryKey: ["menu", "all"], queryFn: ({ signal }) => ok(api.GET("/v1/menu", { signal })) });
  const shop = useQuery({ queryKey: ["settings"], queryFn: ({ signal }) => ok(api.GET("/v1/settings", { signal })) });
  return (
    <>
      <h1>Thử</h1>
      <label>
        Ghi chú <input value={note} onChange={(event) => setNote(event.target.value)} />
      </label>
      <p>Danh mục: {menu.data?.categories.map((c) => c.name).join(", ")}</p>
      <p>Quán: {shop.data?.shop_name}</p>
    </>
  );
}

const screen = (component: Screen["component"]): Screen => ({
  id: "thu",
  title: "Thử",
  order: 1,
  icon: ReceiptIcon,
  component,
});

/** Đếm số lần đọc menu và thông tin quán. Tên trả về có số lần đọc. */
function counted(reply?: (n: number) => Response | Promise<Response | undefined> | undefined) {
  const reads = { menu: 0, settings: 0 };
  handle(
    http.get(at("/v1/menu"), async () => {
      const n = ++reads.menu;
      const name = `Bản ${n}`;
      const custom = await reply?.(n);
      return custom ?? HttpResponse.json({ categories: [{ name }], products: [], modifier_groups: [] });
    }),
    http.get(at("/v1/settings"), () => HttpResponse.json({ shop_name: `Quán ${++reads.settings}` })),
  );
  return reads;
}

test("chỉ tải lại truy vấn của nhóm vừa đổi, và giữ nội dung đang gõ", async () => {
  const reads = counted();
  const { host, user } = await renderScreen(screen(View));
  await page.findByText("Danh mục: Bản 1");
  await page.findByText("Quán: Quán 1");
  const input = page.getByLabelText("Ghi chú");
  await user.type(input, "ít đá");
  act(() => host.change(["menu"]));
  await page.findByText("Danh mục: Bản 2");
  expect(input).toHaveValue("ít đá");
  expect(input).toHaveFocus();
  act(() => host.change(["orders", "nhom-la"]));
  await settle();
  expect(reads).toEqual({ menu: 2, settings: 1 });
  // Vừa nối lại: mọi nhóm được báo.
  act(() => host.change(["menu", "orders", "settings", "shifts"]));
  await page.findByText("Danh mục: Bản 3");
  await page.findByText("Quán: Quán 2");
});

test("thay đổi đến trong lúc đang đọc thì đọc thêm đúng một lần, không bỏ lần đang chạy", async () => {
  const releases: (() => void)[] = [];
  const reads = counted((n) =>
    n === 2 ? new Promise<undefined>((resolve) => releases.push(() => resolve(undefined))) : undefined,
  );
  const { host } = await renderScreen(screen(View));
  await page.findByText("Danh mục: Bản 1");
  act(() => host.change(["menu"]));
  await expect.poll(() => releases.length).toBe(1);
  // Lần đọc số 2 có thể đã chạy trước các thay đổi này.
  for (let i = 0; i < 5; i++) act(() => host.change(["menu"]));
  await settle();
  expect(reads.menu).toBe(2);
  act(() => releases[0]?.());
  await page.findByText("Danh mục: Bản 3");
  await settle();
  expect(reads.menu).toBe(3);
});

test("tải lại hỏng thì giữ dữ liệu cũ, lần báo sau lại đọc", async () => {
  counted((n) => (n === 2 ? offline() : undefined));
  const { host } = await renderScreen(screen(View));
  await page.findByText("Danh mục: Bản 1");
  act(() => host.change(["menu"]));
  await settle();
  expect(page.getByText("Danh mục: Bản 1")).toBeVisible();
  act(() => host.change(["menu"]));
  await page.findByText("Danh mục: Bản 3");
});

test("không còn quyền thì không đọc lại theo từng thay đổi", async () => {
  const reads = counted(() => failure(403, "forbidden"));
  const { host } = await renderScreen(screen(View));
  await expect.poll(() => reads.menu).toBe(1);
  await settle();
  act(() => host.change(["menu"]));
  await settle();
  expect(reads.menu).toBe(1);
});

test("bỏ lời báo của lượt khác, và của người trước sau khi người khác đăng nhập", async () => {
  const reads = counted();
  const { host } = await renderScreen(screen(View));
  await page.findByText("Danh mục: Bản 1");
  const old = host.state.visit;
  act(() => host.change(["menu"], old - 1));
  await settle();
  expect(reads.menu).toBe(1);
  act(() => void host.signIn(staff("hoa")));
  await page.findByText("Danh mục: Bản 2");
  act(() => host.change(["menu"], old));
  await settle();
  expect(reads.menu).toBe(2);
});

test("hết phiên giữa chừng: đăng nhập lại rồi mới có dữ liệu mới, không dồn yêu cầu", async () => {
  const reads = counted();
  const { host } = await renderScreen(screen(View));
  await page.findByText("Danh mục: Bản 1");
  act(() => host.expire());
  for (let i = 0; i < 5; i++) act(() => host.change(["menu"]));
  await settle();
  expect(reads.menu).toBe(1);
  act(() => void host.signIn(host.accounts[0] ?? staff("lan")));
  await page.findByText("Danh mục: Bản 3");
  await settle();
  expect(reads.menu).toBe(3);
});

test("danh sách nhiều trang: đọc lại mọi trang đã tải, không quay về trang đầu", async () => {
  const seen: (string | null)[] = [];
  handle(
    http.get(at("/v1/orders"), ({ request }) => {
      const cursor = new URL(request.url).searchParams.get("cursor");
      seen.push(cursor);
      const id = `${cursor ?? "đầu"} lần ${seen.filter((c) => c === cursor).length}`;
      return HttpResponse.json({ orders: [{ id }], next_cursor: cursor ? undefined : "sau" });
    }),
  );
  function Orders() {
    useChanges({ orders: ["orders"] });
    const orders = useInfiniteQuery({
      queryKey: ["orders", { status: "PAID" }],
      queryFn: ({ signal, pageParam: cursor }) => ok(api.GET("/v1/orders", { signal, params: { query: { cursor } } })),
      initialPageParam: undefined as string | undefined,
      getNextPageParam: (last) => last.next_cursor,
    });
    return (
      <>
        <h1>Đơn</h1>
        <button type="button" onClick={() => void orders.fetchNextPage()}>
          Tải thêm
        </button>
        <p>{orders.data?.pages.flatMap((p) => p.orders.map((o) => o.id)).join(", ")}</p>
      </>
    );
  }
  const { host, user } = await renderScreen(screen(Orders));
  await page.findByText("đầu lần 1");
  await user.click(page.getByRole("button", { name: "Tải thêm" }));
  await page.findByText("đầu lần 1, sau lần 1");
  act(() => host.change(["orders"]));
  expect(await page.findByText("đầu lần 2, sau lần 2")).toBeVisible();
});

test("nhiều hook cùng khóa thì một lời báo chỉ đọc mỗi truy vấn một lần", async () => {
  const reads = counted();
  function Twice() {
    useChanges({ menu: ["menu"] });
    useChanges({ menu: ["menu", "all"], settings: ["settings"] });
    return <View />;
  }
  const { host } = await renderScreen(screen(Twice));
  await page.findByText("Danh mục: Bản 1");
  await page.findByText("Quán: Quán 1");
  act(() => host.change(["menu", "settings"]));
  await page.findByText("Danh mục: Bản 2");
  await settle();
  expect(reads).toEqual({ menu: 2, settings: 2 });
});

describe("truy vấn đang ẩn", () => {
  /** Màn có phần menu mở và đóng được; dữ liệu của phần đó được coi là mới trong một phút. */
  function Hiding() {
    const [open, setOpen] = useState(true);
    useChanges({ menu: ["menu"] });
    return (
      <>
        <h1>Thử</h1>
        <button type="button" onClick={() => setOpen(!open)}>
          Đổi
        </button>
        {open && <Part />}
      </>
    );
  }
  function Part() {
    const menu = useQuery({
      queryKey: ["menu"],
      // Không nhận signal, nên đóng phần này không hủy lần đọc đang chạy.
      queryFn: () => ok(api.GET("/v1/menu")),
      staleTime: 60_000,
    });
    return <p>Danh mục: {menu.data?.categories.map((c) => c.name).join(", ")}</p>;
  }

  test("không đọc ngay, nhưng mở lại thì đọc bản mới", async () => {
    const reads = counted();
    const { host, user } = await renderScreen(screen(Hiding));
    const toggle = () => user.click(page.getByRole("button", { name: "Đổi" }));
    await page.findByText("Danh mục: Bản 1");
    await toggle();
    await toggle();
    await settle();
    expect(reads.menu).toBe(1);
    await toggle();
    act(() => host.change(["menu"]));
    await settle();
    expect(reads.menu).toBe(1);
    await toggle();
    await page.findByText("Danh mục: Bản 2");
  });

  test("lần đọc bắt đầu trước thay đổi mà xong sau khi ẩn thì vẫn bị coi là cũ", async () => {
    let release = () => {};
    const reads = counted((n) =>
      n === 1 ? new Promise<undefined>((resolve) => (release = () => resolve(undefined))) : undefined,
    );
    const { host, user } = await renderScreen(screen(Hiding));
    const toggle = () => user.click(page.getByRole("button", { name: "Đổi" }));
    await expect.poll(() => reads.menu).toBe(1);
    await toggle();
    act(() => host.change(["menu"]));
    act(() => release());
    await settle();
    await toggle();
    await page.findByText("Danh mục: Bản 2");
  });
});
