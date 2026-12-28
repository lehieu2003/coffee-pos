import { screen, within } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import { missing, fakeClock } from "@/test/list";
import { field, open } from "./testing";

fakeClock();

describe("tìm và lọc", () => {
  test("tìm không cần dấu và thứ tự từ", async () => {
    const { click, fill } = await open();
    expect(field("Tìm món")).toHaveAttribute("placeholder", "Tên món");
    for (const [query, name] of [
      ["bac xiu", "Bạc xỉu"],
      ["ĐEN", "Đen đá"],
      [" xỉu  bạc ", "Bạc xỉu"],
      ["ba\u0323c", "Bạc xỉu"],
    ] as const) {
      await fill("Tìm món", query);
      expect(screen.getByRole("row", { name })).toBeInTheDocument();
      expect(screen.getByText("1 món")).toBeInTheDocument();
    }
    await fill("Tìm món", "khong co");
    expect(screen.getByText("Không tìm thấy món nào")).toBeInTheDocument();
    await click("Xem tất cả món");
    expect(screen.getByText("3 món")).toBeInTheDocument();
    expect(field("Tìm món")).toHaveFocus();
  });

  test("lọc theo danh mục; form đang mở thì danh mục là ô chọn", async () => {
    const { click, choose, edit } = await open();
    await click("Theo mùa Ngừng bán");
    expect(screen.getByRole("button", { name: "Theo mùa Ngừng bán" })).toHaveAttribute("aria-current", "true");
    expect(screen.getByText("1 món")).toBeInTheDocument();
    missing("Bạc xỉu");
    await edit("Trà đào");
    await choose("Lọc danh mục", "Tất cả");
    expect(screen.getByRole("row", { name: "Bạc xỉu" })).toBeInTheDocument();
  });

  test("mục ngừng dùng được ghi rõ ở danh sách và trong form", async () => {
    const { user, click, edit } = await open();
    expect(within(screen.getByRole("row", { name: "Trà đào" })).getByText("Đang ẩn: danh mục ngừng bán")).toBeVisible();
    await edit("Trà đào");
    expect(screen.getByRole("combobox", { name: "Danh mục" })).toHaveTextContent("Theo mùa (ngừng bán)");
    expect(screen.getByText("Danh mục ngừng bán nên món này đang bị ẩn")).toBeInTheDocument();
    await click("Thêm nhóm tùy chọn", "combobox");
    expect(screen.getByRole("option", { name: "Đá (ngừng dùng)" })).toBeInTheDocument();
    // Danh sách chọn đang mở thì Esc chỉ đóng danh sách đó.
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("option")).not.toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Sửa món" })).toBeInTheDocument();
  });

  test("giá của món là giá thấp nhất của các size đang bán", async () => {
    await open();
    expect(within(screen.getByRole("row", { name: "Bạc xỉu" })).getAllByText("Từ 35.000đ")[0]).toBeInTheDocument();
    expect(within(screen.getByRole("row", { name: "Đen đá" })).getAllByText("25.000đ")[0]).toBeInTheDocument();
  });

  test("Esc trong ô tìm xóa chữ, Esc nữa đóng khung; có thay đổi thì hỏi trước", async () => {
    const { user, edit, fill } = await open();
    await edit("Bạc xỉu");
    await fill("Tìm món", "xiu bac");
    await user.keyboard("{Escape}");
    expect(field("Tìm món")).toHaveValue("");
    expect(screen.getByRole("heading", { name: "Sửa món" })).toBeInTheDocument();
    await user.keyboard("{Escape}");
    missing("Sửa món");
    await edit("Bạc xỉu");
    await fill("Tên món", "Bạc xỉu đá");
    await user.keyboard("{Escape}");
    expect(screen.getByRole("alertdialog", { name: "Bỏ thay đổi của Bạc xỉu?" })).toBeInTheDocument();
  });

  test("đóng khung thì bàn phím về hàng vừa mở, mũi tên mở hàng kế, Enter vào form", async () => {
    const { user, click, edit } = await open();
    await edit("Bạc xỉu");
    await click("Đóng");
    expect(screen.getByRole("row", { name: "Bạc xỉu" })).toHaveFocus();
    await user.keyboard("{ArrowDown}");
    expect(field("Tên món")).toHaveValue("Đen đá");
    expect(screen.getByRole("row", { name: "Đen đá" })).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(field("Tên món")).toHaveFocus();
  });
});
