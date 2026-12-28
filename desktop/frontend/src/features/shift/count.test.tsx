import { screen, waitFor, within } from "@testing-library/react";
import { expect, test } from "vitest";
import type { Schemas } from "@/platform/api";
import { failure } from "@/test/server";
import {
  announce,
  busyServer,
  cashier,
  countAgain,
  countFirst,
  enterTotal,
  everything,
  secrets,
  show,
} from "./testing";

const waitingOrder: Schemas["Order"] = {
  id: "don-1",
  number: "042",
  business_day: "2026-12-27",
  status: "PENDING_PAYMENT",
  payment_status: "UNPAID",
  lines: [],
  subtotal: 35_000,
  discount: 0,
  total: 35_000,
  created_by: { id: "id-hoa", display_name: "Hoa" },
  created_at: "2026-12-27T16:58:00Z",
};

const total = () => screen.getByRole("status", { name: "Tổng đếm được" });

test("trước khi ghi lần đếm, không chỗ nào để lộ số đáng có", async () => {
  const server = busyServer();
  const view = await show({ server });
  await screen.findByText("Đang bán");
  expect(everything()).not.toMatch(secrets);
  await enterTotal(view, "600.000");
  expect(screen.getByText(/Bắt đầu đếm là ngừng bán/)).toBeVisible();
  expect(everything()).not.toMatch(secrets);
  await view.click("Ghi lần đếm");
  await screen.findByRole("alertdialog");
  expect(everything()).not.toMatch(secrets);
  await view.confirm("Hủy");
  server.fail("countShift", () => failure(503, "unavailable", "Máy chủ đang bận"));
  await view.click("Ghi lần đếm");
  await view.confirm("Ngừng bán và ghi");
  await screen.findByRole("button", { name: "Gửi lại" });
  expect(everything()).not.toMatch(secrets);
  // App cũng không tự đọc đơn đã bán để cộng.
  expect(server.reads.filter((path) => path.startsWith("/v1/orders"))).toEqual(["/v1/orders?status=PENDING_PAYMENT"]);
});

test("hỏi lại một lần trước khi ngừng bán; Hủy thì chưa gửi gì", async () => {
  const view = await show({ server: busyServer() });
  await enterTotal(view, "620.000");
  await view.click("Ghi lần đếm");
  const asking = await screen.findByRole("alertdialog", { name: "Ngừng bán và ghi lần đếm 620.000đ?" });
  expect(within(asking).getByText(/không quay lại bán được/)).toBeVisible();
  expect(within(asking).getByRole("button", { name: "Hủy" })).toHaveFocus();
  await view.confirm("Hủy");
  expect(view.server.of("countShift")).toEqual([]);
  expect(screen.getByRole("textbox", { name: "Tổng tiền trong két" })).toHaveValue("620.000");
});

test("đếm theo mệnh giá cộng ngay khi gõ, và đổi cách đếm không mất số", async () => {
  const { server, click, fill, openTab, confirm } = await show({ server: busyServer() });
  await click("Đếm két");
  await fill("500.000đ", "1");
  await fill("20.000đ", "6");
  expect(total()).toHaveTextContent("620.000đ");
  await openTab("Nhập tổng");
  expect(total()).not.toHaveTextContent("620.000đ");
  await fill("Tổng tiền trong két", "700.000");
  expect(total()).toHaveTextContent("700.000đ");
  await openTab("Theo mệnh giá");
  expect(screen.getByRole("textbox", { name: "20.000đ" })).toHaveValue("6");
  expect(total()).toHaveTextContent("620.000đ");
  await openTab("Nhập tổng");
  expect(screen.getByRole("textbox", { name: "Tổng tiền trong két" })).toHaveValue("700.000");
  await openTab("Theo mệnh giá");
  await click("Ghi lần đếm");
  await confirm("Ngừng bán và ghi");
  expect(await screen.findAllByText("Thiếu 20.000đ")).not.toHaveLength(0);
  expect(server.of("countShift").map((w) => w.text)).toEqual(['{"counted_cash":620000}']);
});

test("ô mệnh giá gõ sai hoặc chưa nhập gì thì không hỏi và không gửi", async () => {
  const { server, click, fill } = await show({ server: busyServer() });
  await click("Đếm két");
  await click("Ghi lần đếm");
  expect(await screen.findByText("Nhập số tờ của ít nhất một mệnh giá")).toBeVisible();
  await fill("20.000đ", "1,5");
  await click("Ghi lần đếm");
  expect(await screen.findByText("Nhập số tờ, như 12")).toBeVisible();
  expect(screen.getByRole("textbox", { name: "20.000đ" })).toHaveFocus();
  expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  expect(server.of("countShift")).toEqual([]);
});

test("đếm lại: mọi lần đếm còn đó, mỗi lần có chênh lệch của nó", async () => {
  const view = await show({ server: busyServer() });
  await countFirst(view, "0");
  await countAgain(view, "620.000");
  await countAgain(view, "640.000");
  const counts = await screen.findByRole("list", { name: "Các lần đếm" });
  await waitFor(() => expect(within(counts).getAllByRole("listitem")).toHaveLength(3));
  expect(
    within(counts)
      .getAllByRole("listitem")
      .map((row) => row.textContent),
  ).toEqual([
    expect.stringMatching(/Lần 1.*Lan.*0đ.*Thiếu 640\.000đ/),
    expect.stringMatching(/Lần 2.*Lan.*620\.000đ.*Thiếu 20\.000đ/),
    expect.stringMatching(/Lần 3.*Lan.*640\.000đ.*Khớp/),
  ]);
});

test("lúc đếm lại thì kết quả lần trước được che", async () => {
  const view = await show({ server: busyServer() });
  await countFirst(view, "620.000");
  await view.click("Đếm lại");
  expect(screen.queryByText(/Bắt đầu đếm là ngừng bán/)).not.toBeInTheDocument();
  expect(everything()).not.toMatch(secrets);
  // Bắt đầu lại từ ô trống.
  expect(screen.getByRole("textbox", { name: "Tổng tiền trong két" })).toHaveValue("");
});

test("còn đơn chờ thanh toán: hiện các đơn, kể cả của hôm trước, và lối đến màn Đơn hàng", async () => {
  const server = busyServer();
  server.waiting = [waitingOrder];
  const view = await show({ server, orders: true });
  await enterTotal(view, "640.000");
  const orders = await screen.findByRole("list", { name: "Đơn chờ thanh toán" });
  expect(within(orders).getByText(/042/)).toBeVisible();
  expect(within(orders).getByText(/23:58 27\/12/)).toBeVisible();
  expect(screen.getByRole("button", { name: "Ghi lần đếm" })).toBeDisabled();
  await view.click("Đến màn Đơn hàng");
  expect(await screen.findByRole("heading", { name: "Màn Đơn hàng" })).toBeVisible();
});

test("thu xong đơn chờ ở máy khác thì đếm được ngay, số đã nhập còn nguyên", async () => {
  const server = busyServer();
  server.waiting = [waitingOrder];
  const view = await show({ server });
  await enterTotal(view, "640.000");
  await screen.findByRole("list", { name: "Đơn chờ thanh toán" });
  expect(screen.queryByRole("button", { name: "Đến màn Đơn hàng" })).not.toBeInTheDocument();
  server.waiting = [];
  announce("orders");
  await waitFor(() => expect(screen.getByRole("button", { name: "Ghi lần đếm" })).toBeEnabled());
  expect(screen.getByRole("textbox", { name: "Tổng tiền trong két" })).toHaveValue("640.000");
});

test("đơn chờ xuất hiện đúng lúc gửi: server từ chối, màn hiện đơn đó và giữ số", async () => {
  const server = busyServer();
  const view = await show({ server });
  await enterTotal(view, "640.000");
  await view.click("Ghi lần đếm");
  server.waiting = [waitingOrder];
  await view.confirm("Ngừng bán và ghi");
  expect(await screen.findByRole("list", { name: "Đơn chờ thanh toán" })).toBeVisible();
  expect(screen.getByText(/Còn đơn chờ thanh toán, hãy thu tiền/)).toBeVisible();
  expect(screen.getByRole("textbox", { name: "Tổng tiền trong két" })).toHaveValue("640.000");
});

test("không được xem đơn thì không hỏi danh sách đơn, và vẫn đếm được", async () => {
  const view = await show({ server: busyServer(), permissions: cashier.filter((p) => p !== "orders.read") });
  await countFirst(view, "640.000");
  expect(await screen.findAllByText("Khớp")).not.toHaveLength(0);
  expect(view.server.reads.some((path) => path.startsWith("/v1/orders"))).toBe(false);
});

test("máy khác đếm trước trong lúc đang đếm: báo có lần đếm đó, không lộ kết quả, số còn nguyên", async () => {
  const view = await show({ server: busyServer() });
  await enterTotal(view, "615.000");
  view.server.count("ca-1", 640_000, { id: "id-hoa", display_name: "Hoa" });
  announce("shifts");
  expect(await screen.findByText(/Hoa vừa ghi một lần đếm/)).toBeVisible();
  expect(everything()).not.toMatch(secrets);
  expect(screen.getByRole("textbox", { name: "Tổng tiền trong két" })).toHaveValue("615.000");
  await view.click("Ghi lần đếm");
  await view.confirm("Ghi lần đếm");
  expect(await screen.findAllByText("Thiếu 25.000đ")).not.toHaveLength(0);
});
