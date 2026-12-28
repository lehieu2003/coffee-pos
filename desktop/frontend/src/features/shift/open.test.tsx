import { screen } from "@testing-library/react";
import { expect, test } from "vitest";
import { failure, offline } from "@/test/server";
import { ShiftServer } from "@/test/shift-server";
import { announce, cashier, manager, show } from "./testing";

test("chưa mở ca thì nhập tiền đầu ca và mở", async () => {
  const { server, fill, click } = await show();
  expect(await screen.findByText("Chưa mở ca")).toBeVisible();
  await fill("Tiền đầu ca", "500.000");
  await click("Mở ca");
  expect(await screen.findByText("Đang bán")).toBeVisible();
  expect(screen.getByText("500.000đ")).toBeVisible();
  expect(screen.getByText("Chưa có khoản thu, chi khác")).toBeVisible();
  const [sent] = server.of("openShift");
  expect(sent?.text).toBe('{"opening_cash":500000}');
  expect(sent?.key).toMatch(/^[0-9a-f-]{36}$/);
});

test("tiền đầu ca gõ sai thì báo ngay dưới ô và không gửi", async () => {
  const { server, fill, click } = await show();
  await click("Mở ca");
  expect(await screen.findByText(/^Nhập số tiền từ 0đ/)).toBeVisible();
  await fill("Tiền đầu ca", "500");
  await click("Mở ca");
  expect(await screen.findByText(/hãy nhập 500.000/)).toBeVisible();
  expect(screen.getByRole("textbox", { name: "Tiền đầu ca" })).toHaveFocus();
  expect(server.writes).toEqual([]);
});

test("bấm hai lần chỉ gửi một lần", async () => {
  const server = new ShiftServer();
  const release = server.hold("openShift");
  const { fill, user } = await show({ server });
  await screen.findByText("Chưa mở ca");
  await fill("Tiền đầu ca", "500.000");
  await user.dblClick(screen.getByRole("button", { name: "Mở ca" }));
  release();
  expect(await screen.findByText("Đang bán")).toBeVisible();
  expect(server.of("openShift")).toHaveLength(1);
});

test("máy khác vừa mở ca trước thì nói rõ và hiện ca đó", async () => {
  const { server, fill, click } = await show();
  await screen.findByText("Chưa mở ca");
  server.open(300_000, { id: "id-hoa", display_name: "Hoa" });
  await fill("Tiền đầu ca", "500.000");
  await click("Mở ca");
  expect(await screen.findByText("Đang bán")).toBeVisible();
  expect(screen.getByText("Đã có ca chưa chốt, hãy tải lại để xem ca đó")).toBeVisible();
  expect(screen.getByText("300.000đ")).toBeVisible();
});

test("máy khác mở ca thì màn này tự đổi theo", async () => {
  const { server } = await show();
  await screen.findByText("Chưa mở ca");
  server.open(300_000, { id: "id-hoa", display_name: "Hoa" });
  announce("shifts");
  expect(await screen.findByText("Đang bán")).toBeVisible();
  expect(screen.getByText(/Hoa/)).toBeVisible();
});

test("tải ca bị lỗi thì nói lý do và thử lại được", async () => {
  const server = new ShiftServer();
  server.fail("getCurrentShift", offline);
  const { click } = await show({ server });
  expect(await screen.findByText(/Không kết nối được máy chủ/)).toBeVisible();
  server.fail("getCurrentShift", null);
  await click("Thử lại");
  expect(await screen.findByText("Chưa mở ca")).toBeVisible();
});

test("thu ngân không thấy lịch sử ca và không đọc nó; quản lý thì thấy", async () => {
  const view = await show({ permissions: cashier });
  await screen.findByText("Chưa mở ca");
  expect(screen.queryByRole("tab")).not.toBeInTheDocument();
  expect(view.server.reads).toEqual(["/v1/shifts/current"]);
  view.quit();
  await show({ permissions: manager });
  expect(await screen.findByRole("tab", { name: "Lịch sử ca" })).toBeVisible();
});

test("lỗi của server hiện ngay cạnh nút, số đã nhập còn nguyên", async () => {
  const server = new ShiftServer();
  server.fail("openShift", () => failure(400, "invalid_request", "Nội dung không đúng"));
  const { fill, click } = await show({ server });
  await fill("Tiền đầu ca", "500.000");
  await click("Mở ca");
  expect(await screen.findByText("Nội dung không đúng")).toBeVisible();
  expect(screen.getByRole("textbox", { name: "Tiền đầu ca" })).toHaveValue("500.000");
});
