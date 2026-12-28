import { act, screen } from "@testing-library/react";
import { expect, test } from "vitest";
import { reconnect } from "@/test/list";
import { button, line, lines, open, reason, tile } from "./testing";

test("sửa một dòng: khung mở với những gì đã chọn, lưu thì đổi đúng dòng đó", async () => {
  const { user, add, click } = await open();
  await add("Trà đào");
  await click("50% đường");
  await click("Thêm vào đơn");
  await add();
  await user.click(line(0).getByRole("button", { name: /^Sửa Trà đào/ }));
  expect(button("50% đường")).toHaveAttribute("aria-pressed", "true");
  await click("100% đường");
  await click("Lưu");
  expect(line(0).getByText("100% đường")).toBeInTheDocument();
  expect(lines()).toHaveLength(2);
  expect(line(0).getByRole("button", { name: /^Sửa Trà đào/ })).toHaveFocus();
});

test("tăng, giảm; còn một thì nút giảm thành nút bỏ món", async () => {
  const { user, add } = await open();
  await add();
  await user.click(line().getByRole("button", { name: "Thêm một Cà phê sữa đá" }));
  expect(line().getByText("2")).toBeInTheDocument();
  await user.click(line().getByRole("button", { name: "Bớt một Cà phê sữa đá" }));
  await user.click(line().getByRole("button", { name: "Bỏ Cà phê sữa đá" }));
  expect(lines()).toHaveLength(0);
  expect(screen.getByText("Bấm món để thêm vào đơn")).toBeInTheDocument();
  expect(document.body).not.toHaveFocus();
});

test("bỏ món từ khung sửa", async () => {
  const { user, add, click } = await open();
  await add();
  await add("Trà đá");
  await user.click(line(0).getByRole("button", { name: /^Sửa/ }));
  await click("Bỏ khỏi đơn");
  expect(lines()).toHaveLength(1);
});

test("xóa cả đơn thì hỏi lại", async () => {
  const { add, click } = await open();
  await add();
  await add();
  await click("Xóa đơn");
  expect(screen.getByRole("alertdialog", { name: "Xóa 2 món trong đơn?" })).toBeInTheDocument();
  await click("Hủy");
  expect(lines()).toHaveLength(1);
  await click("Xóa đơn");
  await click("Xóa hết món");
  expect(lines()).toHaveLength(0);
});

test("món hết hàng khi đơn đang mở: thấy ngay ở đúng dòng, không tự xóa, và nút thu tiền khóa", async () => {
  const { shop, add } = await open();
  await add();
  await add("Trà đá");
  Object.assign(shop.menu.products[4] ?? {}, { sold_out: true });
  reconnect();
  expect(await line(1).findByText("Hết hàng")).toBeInTheDocument();
  expect(line(0).queryByText("Hết hàng")).not.toBeInTheDocument();
  expect(tile("Trà đá")).toBeDisabled();
  expect(reason()).toBe("Có món không bán được");
  await act(async () => line(1).getByRole("button", { name: "Bỏ Trà đá" }).click());
  expect(lines()).toHaveLength(1);
});

test("tùy chọn ngừng dùng thì nói tên nó, và bấm vào dòng để chọn lại", async () => {
  const { shop, user, add, click } = await open();
  await add("Trà đào");
  await click("50% đường");
  await click("Thêm vào đơn");
  Object.assign(shop.menu.modifier_groups[0]?.modifiers[0] ?? {}, { active: false });
  reconnect();
  expect(await line().findByText("50% đường đã ngừng dùng")).toBeInTheDocument();
  await user.click(line().getByRole("button", { name: /^Chọn lại Trà đào/ }));
  await click("100% đường");
  await click("Lưu");
  expect(line().queryByText(/ngừng dùng/)).not.toBeInTheDocument();
});
