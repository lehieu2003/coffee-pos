import { screen, within } from "@testing-library/react";
import { expect, test } from "vitest";
import { announce, busyServer, show } from "./testing";

const list = () => screen.findByRole("list", { name: "Thu, chi khác" });

test("ghi khoản chi: gửi đúng nội dung, đóng form và hiện trong danh sách", async () => {
  const { server, click, fill } = await show({ server: busyServer() });
  await click("Chi khác");
  await fill("Số tiền", "45k");
  await fill("Lý do", "  Mua ống hút ");
  await click("Ghi khoản chi");
  expect(await within(await list()).findByText("Mua ống hút")).toBeVisible();
  expect(server.of("addCashMovement").map((w) => JSON.parse(w.text))).toEqual([
    { kind: "out", amount: 45_000, reason: "Mua ống hút" },
  ]);
  expect(screen.queryByRole("textbox", { name: "Số tiền" })).not.toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Chi khác" })).toHaveFocus();
});

test("danh sách nói rõ thu hay chi, ai ghi, và không cộng tổng", async () => {
  await show({ server: busyServer() });
  const rows = within(await list()).getAllByRole("listitem");
  expect(rows.map((row) => row.textContent)).toEqual([
    expect.stringMatching(/Thu khác.*Tiền lẻ.*Lan.*50\.000đ/),
    expect.stringMatching(/Chi khác.*Mua đá.*Lan.*30\.000đ/),
  ]);
  expect(document.body).not.toHaveTextContent(/520\.000/);
});

test("thiếu số tiền hoặc lý do thì không gửi", async () => {
  const { server, click, fill } = await show({ server: busyServer() });
  await click("Thu khác");
  await fill("Số tiền", "0");
  await click("Ghi khoản thu");
  expect(await screen.findByText("Số tiền phải lớn hơn 0đ")).toBeVisible();
  expect(screen.getByText("Nhập lý do")).toBeVisible();
  await fill("Số tiền", "20.000");
  await fill("Lý do", "a".repeat(201));
  await click("Ghi khoản thu");
  expect(await screen.findByText("Lý do dài tối đa 200 ký tự")).toBeVisible();
  expect(server.of("addCashMovement")).toEqual([]);
});

test("đang nhập mà máy khác bắt đầu đếm thì chữ còn nguyên, và server nói vì sao không ghi được", async () => {
  const { server, click, fill } = await show({ server: busyServer() });
  await click("Chi khác");
  await fill("Số tiền", "45.000");
  await fill("Lý do", "Mua đường");
  server.count("ca-1", 640_000, { id: "id-hoa", display_name: "Hoa" });
  announce("shifts");
  expect(await screen.findByText("Đang đếm két")).toBeVisible();
  expect(screen.getByRole("textbox", { name: "Lý do" })).toHaveValue("Mua đường");
  await click("Ghi khoản chi");
  expect(await screen.findByText("Ca đang đếm két, không ghi thu chi được nữa")).toBeVisible();
  expect(screen.getByRole("textbox", { name: "Số tiền" })).toHaveValue("45.000");
});

test("rời form có chữ thì hỏi trước", async () => {
  const { click, fill, user } = await show({ server: busyServer() });
  await click("Chi khác");
  await fill("Số tiền", "45.000");
  await user.keyboard("{Escape}");
  expect(await screen.findByRole("alertdialog", { name: "Bỏ khoản chi đang nhập?" })).toBeVisible();
});
