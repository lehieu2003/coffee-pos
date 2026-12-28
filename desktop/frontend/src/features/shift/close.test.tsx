import { screen, waitFor, within } from "@testing-library/react";
import { expect, test } from "vitest";
import { failure } from "@/test/server";
import { announce, busyServer, countFirst, show } from "./testing";

const hoa = { id: "id-hoa", display_name: "Hoa" };

test("két khớp thì chốt không cần ghi chú, và thu ngân thấy kết quả cho đến khi bấm Xong", async () => {
  const view = await show({ server: busyServer() });
  await countFirst(view, "640.000");
  await view.click("Chốt ca");
  expect(await screen.findByRole("alertdialog", { name: "Chốt ca, két khớp?" })).toBeVisible();
  await view.confirm("Chốt ca");
  expect(await screen.findByRole("heading", { name: "Đã chốt ca" })).toBeVisible();
  expect(screen.getByRole("list", { name: "Các lần đếm" })).toBeVisible();
  expect(view.server.of("closeShift").map((w) => JSON.parse(w.text))).toEqual([{ count_id: "dem-1" }]);
  await view.click("Xong");
  expect(await screen.findByText("Chưa mở ca")).toBeVisible();
});

test("lệch mà chưa ghi chú: server đòi thì hiện ngay ở ô ghi chú, ghi rồi thì chốt được", async () => {
  const view = await show({ server: busyServer() });
  await countFirst(view, "620.000");
  await view.click("Chốt ca");
  expect(await screen.findByRole("alertdialog", { name: "Chốt ca, két thiếu 20.000đ?" })).toBeVisible();
  await view.confirm("Chốt ca");
  expect(await screen.findByText("Tiền trong két bị chênh lệch, hãy ghi chú lý do")).toBeVisible();
  await waitFor(() => expect(screen.getByRole("textbox", { name: "Ghi chú" })).toHaveFocus());
  await view.fill("Ghi chú", "Trả nhầm tiền thừa");
  await view.click("Chốt ca");
  await view.confirm("Chốt ca");
  expect(await screen.findByRole("heading", { name: "Đã chốt ca" })).toBeVisible();
  expect(screen.getByText("Trả nhầm tiền thừa")).toBeVisible();
  expect(new Set(view.server.of("closeShift").map((w) => w.key)).size).toBe(2);
});

test("quy tắc ghi chú là của server: két khớp mà server vẫn đòi thì màn cũng hiện lỗi đó", async () => {
  const server = busyServer();
  const view = await show({ server });
  await countFirst(view, "640.000");
  server.fail("closeShift", () => failure(400, "note_required", "Đã đếm nhiều lần, hãy ghi chú", "note"));
  await view.click("Chốt ca");
  await view.confirm("Chốt ca");
  expect(await screen.findByText("Đã đếm nhiều lần, hãy ghi chú")).toBeVisible();
});

test("kết quả cho thấy cách tính số đáng có", async () => {
  const view = await show({ server: busyServer() });
  await countFirst(view, "645.000");
  const result = await screen.findByRole("group", { name: "Kết quả đếm két" });
  for (const text of ["500.000đ", "120.000đ", "50.000đ", "-30.000đ", "640.000đ", "645.000đ"]) {
    expect(within(result).getByText(text)).toBeVisible();
  }
  expect(within(result).getByText("Thừa 5.000đ")).toBeVisible();
});

test("két vừa được đếm lại ở máy khác thì không chốt theo số cũ, và ghi chú còn nguyên", async () => {
  const view = await show({ server: busyServer() });
  await countFirst(view, "620.000");
  await view.fill("Ghi chú", "Thiếu tiền lẻ");
  await view.click("Chốt ca");
  view.server.count("ca-1", 640_000, hoa);
  await view.confirm("Chốt ca");
  expect(await screen.findByText("Két vừa được đếm lại, hãy xem kết quả mới rồi chốt")).toBeVisible();
  expect(await screen.findByText(/Lần 2/)).toBeVisible();
  expect(screen.getByRole("textbox", { name: "Ghi chú" })).toHaveValue("Thiếu tiền lẻ");
});

test("máy khác chốt ca thì màn này nói rõ, không im lặng về màn mở ca", async () => {
  const view = await show({ server: busyServer() });
  await countFirst(view, "640.000");
  await screen.findByRole("button", { name: "Chốt ca" });
  view.server.close("ca-1", { count_id: "dem-1" }, hoa);
  announce("shifts");
  expect(await screen.findByText("Ca vừa được chốt ở máy khác")).toBeVisible();
  expect(await screen.findByText("Chưa mở ca")).toBeVisible();
});

test("mạng chậm sau khi chốt: bấm Xong thì về màn mở ca ngay, không báo nhầm là máy khác chốt", async () => {
  const view = await show({ server: busyServer() });
  await countFirst(view, "640.000");
  await view.click("Chốt ca");
  const release = view.server.hold("getCurrentShift");
  await view.confirm("Chốt ca");
  await view.click("Xong");
  expect(await screen.findByText("Chưa mở ca")).toBeVisible();
  release();
  await waitFor(() => expect(view.server.reads.length).toBeGreaterThan(2));
  expect(screen.queryByText("Ca vừa được chốt ở máy khác")).not.toBeInTheDocument();
});
