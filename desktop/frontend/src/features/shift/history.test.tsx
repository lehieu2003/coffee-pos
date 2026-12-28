import { screen, waitFor, within } from "@testing-library/react";
import { expect, test } from "vitest";
import { offline } from "@/test/server";
import { ShiftServer } from "@/test/shift-server";
import { announce, busyServer, everything, manager, secrets, show } from "./testing";

const lan = { id: "id-lan", display_name: "Lan" };

/** Một ca đã chốt: đếm 0 để dò rồi đếm lại cho khớp. */
function probed(): ShiftServer {
  const server = busyServer();
  server.count("ca-1", 0, lan);
  server.count("ca-1", 640_000, lan);
  server.close("ca-1", { count_id: "dem-2", note: "Đếm nhầm lần đầu" }, lan);
  return server;
}

test("mỗi ca hiện chênh lệch và số lần đếm; mở ca thì thấy mọi lần đếm", async () => {
  const { openTab, click } = await show({ server: probed(), permissions: manager });
  await openTab("Lịch sử ca");
  const row = await screen.findByRole("row", { name: /^Ca / });
  expect(row).toHaveTextContent("Khớp");
  expect(row).toHaveTextContent("2 lần");
  await click(/^Ca /, "row");
  const counts = await screen.findByRole("list", { name: "Các lần đếm" });
  expect(within(counts).getByText("Thiếu 640.000đ")).toBeVisible();
  expect(within(counts).getByText("Khớp")).toBeVisible();
  expect(screen.getByText("Đếm nhầm lần đầu")).toBeVisible();
  await click("Đóng");
  expect(screen.queryByRole("list", { name: "Các lần đếm" })).not.toBeInTheDocument();
  expect(screen.getByRole("row", { name: /^Ca / })).toHaveFocus();
});

test("ca đang bán cũng nằm trong lịch sử nhưng không lộ số đáng có", async () => {
  const { openTab, click } = await show({ server: busyServer(), permissions: manager });
  await openTab("Lịch sử ca");
  expect(await screen.findByRole("tab", { name: "Lịch sử ca" })).toHaveFocus();
  await click(/^Ca /, "row");
  await screen.findByRole("list", { name: "Thu, chi khác" });
  // Tên cột "Chênh lệch" thì được, vì nó không nói gì về ca này.
  expect(everything().replaceAll("Chênh lệch", "")).not.toMatch(secrets);
});

test("tải thêm ca cũ hơn, và ca mới từ máy khác tự hiện mà không mất phần đã tải", async () => {
  const server = new ShiftServer();
  for (let i = 1; i <= 60; i++) {
    server.open(100_000, lan);
    server.count(`ca-${i}`, 100_000, lan);
    server.close(`ca-${i}`, { count_id: "dem-1" }, lan);
  }
  const { openTab, click } = await show({ server, permissions: manager });
  await openTab("Lịch sử ca");
  const rows = () => screen.getAllByRole("row", { name: /^Ca / });
  await screen.findAllByRole("row", { name: /^Ca / });
  expect(rows()).toHaveLength(50);
  await click("Xem ca cũ hơn");
  await waitFor(() => expect(rows()).toHaveLength(60));
  expect(screen.queryByRole("button", { name: "Xem ca cũ hơn" })).not.toBeInTheDocument();
  server.open(200_000, lan);
  announce("shifts");
  await waitFor(() => expect(rows()).toHaveLength(61));
});

test("chưa có ca nào, và tải lỗi", async () => {
  const server = new ShiftServer();
  server.fail("listShifts", offline);
  const { openTab, click } = await show({ server, permissions: manager });
  await openTab("Lịch sử ca");
  expect(await screen.findByText(/Không kết nối được máy chủ/)).toBeVisible();
  server.fail("listShifts", null);
  await click("Thử lại");
  expect(await screen.findByText("Chưa có ca nào")).toBeVisible();
});
