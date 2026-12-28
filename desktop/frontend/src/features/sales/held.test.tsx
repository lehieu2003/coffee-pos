import { screen, waitFor, within } from "@testing-library/react";
import { expect, test } from "vitest";
import { button, line, lines, open, total } from "./testing";

const rows = () => within(screen.getByRole("list", { name: "Các đơn lưu chờ" })).getAllByRole("listitem");

test("đơn trống thì không lưu chờ được, chưa có đơn lưu thì không mở danh sách được", async () => {
  await open();
  expect(button("Lưu chờ")).toBeDisabled();
  expect(button("Đã lưu (0)")).toBeDisabled();
});

test("lưu chờ kèm ghi chú, rồi lấy lại đủ món và báo giá lại", async () => {
  const { user, add, click } = await open();
  await add();
  await add();
  await click("Lưu chờ");
  expect(screen.getByRole("textbox", { name: "Ghi chú" })).toHaveFocus();
  await user.keyboard("bàn 5{Enter}");
  expect(lines()).toHaveLength(0);
  await click("Đã lưu (1)");
  const [row] = rows();
  expect(row).toHaveTextContent(/\d\d:\d\d/);
  expect(row).toHaveTextContent("2 món");
  expect(row).toHaveTextContent("bàn 5");
  expect(row).toHaveTextContent("2 Cà phê sữa đá");
  await click(/^Lấy lại đơn/);
  expect(line().getByText("2")).toBeInTheDocument();
  await waitFor(() => expect(total()).toBe("58.000đ"));
  expect(button("Đã lưu (0)")).toBeDisabled();
  // Ghi chú được điền sẵn khi cất lại.
  await click("Lưu chờ");
  expect(screen.getByRole("textbox", { name: "Ghi chú" })).toHaveValue("bàn 5");
});

test("lấy lại khi đơn hiện tại có món thì đơn đó được cất", async () => {
  const { add, click } = await open();
  await add();
  await click("Lưu chờ");
  await click("Lưu chờ");
  await add("Trà đá");
  await click("Đã lưu (1)");
  await click(/^Lấy lại đơn/);
  expect(line().getByText("Cà phê sữa đá")).toBeInTheDocument();
  expect(await screen.findByText("Đơn đang nhập đã được lưu chờ")).toBeInTheDocument();
  await click("Đã lưu (1)");
  expect(rows()[0]).toHaveTextContent("Trà đá");
});

test("xóa đơn lưu chờ phải hỏi lại", async () => {
  const { add, click } = await open();
  await add();
  await click("Lưu chờ");
  await click("Lưu chờ");
  await click("Đã lưu (1)");
  await click(/^Xóa đơn lưu chờ/);
  expect(screen.getByRole("alertdialog", { name: /^Xóa đơn lưu chờ lúc/ })).toBeInTheDocument();
  await click("Hủy");
  expect(rows()).toHaveLength(1);
  await click(/^Xóa đơn lưu chờ/);
  await click("Xóa đơn");
  expect(await screen.findByText("Không có đơn lưu chờ")).toBeInTheDocument();
});

test("đủ 20 đơn thì báo trong hộp và đơn hiện tại còn nguyên", async () => {
  const { add, click } = await open();
  for (let i = 0; i < 20; i++) {
    // oxlint-disable-next-line no-await-in-loop -- Từng thao tác của người dùng.
    await add("Trà đá");
    // oxlint-disable-next-line no-await-in-loop
    await click("Lưu chờ");
    // oxlint-disable-next-line no-await-in-loop
    await click("Lưu chờ");
  }
  await add();
  await click("Lưu chờ");
  await click("Lưu chờ");
  expect(screen.getByRole("alert")).toHaveTextContent("20 giỏ lưu chờ");
  await click("Hủy");
  expect(lines()).toHaveLength(1);
});
