import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import { calls, fakeClock, missing, reconnect } from "@/test/list";
import { field, open } from "./testing";

fakeClock();

describe("nội dung chưa lưu", () => {
  test.each([
    ["đóng", "Đóng", "button"],
    ["hủy", "Hủy", "button"],
    ["đổi món", "Đen đá", "row"],
    ["đổi tab", "Nhóm tùy chọn", "tab"],
    ["thêm món", "Thêm món", "button"],
  ])("%s thì hỏi trước", async (_, name, role) => {
    const { shop, user, click, edit, fill } = await open();
    await edit("Bạc xỉu");
    await fill("Tên món", "Bạc xỉu đá");
    await click(name, role);
    expect(screen.getByRole("alertdialog", { name: "Bỏ thay đổi của Bạc xỉu?" })).toBeInTheDocument();
    await user.keyboard("{Escape}");
    expect(field("Tên món")).toHaveValue("Bạc xỉu đá");
    await click(name, role);
    await click("Bỏ thay đổi");
    await waitFor(() => expect(screen.queryByDisplayValue("Bạc xỉu đá")).not.toBeInTheDocument());
    expect(shop.of("updateProduct")).toHaveLength(0);
  });

  test("món, nhóm và danh mục đang nhập có câu hỏi riêng", async () => {
    const { click, fill } = await open();
    for (const [add, name, question] of [
      ["Thêm danh mục", "Tên danh mục", "Bỏ danh mục đang nhập?"],
      ["Thêm món", "Tên món", "Bỏ món đang nhập?"],
    ] as const) {
      await click(add);
      await fill(name, "X");
      await click("Đóng");
      expect(screen.getByRole("alertdialog", { name: question })).toBeInTheDocument();
      await click("Bỏ thay đổi");
    }
    await click("Nhóm tùy chọn", "tab");
    await click("Thêm nhóm");
    await fill("Tên nhóm", "X");
    await click("Đóng");
    expect(screen.getByRole("alertdialog", { name: "Bỏ nhóm đang nhập?" })).toBeInTheDocument();
  });

  test.each([
    ["món", "Tên món"],
    ["nhóm", "Tên nhóm"],
  ])("%s kia vừa được người khác đổi trong lúc hỏi thì mở bản mới nhất", async (kind, name) => {
    const { shop, click, edit, editGroup, fill } = await open();
    await (kind === "món" ? edit("Bạc xỉu") : editGroup("Đường"));
    await fill(name, "Đang sửa");
    await click(kind === "món" ? "Đen đá" : "Sửa nhóm Topping", kind === "món" ? "row" : "button");
    const other = kind === "món" ? shop.menu.products[1] : shop.menu.modifier_groups[2];
    Object.assign(other ?? {}, { name: "Tên mới", version: 9 });
    // Có mạng lại thì danh sách tải lại, dù hộp hỏi đang mở.
    reconnect();
    await calls(shop, "getMenu", 2);
    await click("Bỏ thay đổi");
    await waitFor(() => expect(field(name)).toHaveValue("Tên mới"));
  });

  test("không sửa gì thì đổi món và đóng ngay", async () => {
    const { user, click, edit } = await open();
    await edit("Bạc xỉu");
    await user.click(field("Giá size 1"));
    await click("Đen đá", "row");
    expect(field("Tên món")).toHaveValue("Đen đá");
    await click("Đóng");
    missing("Sửa món", "Bỏ thay đổi");
  });

  test("đăng xuất hỏi về form; đang lưu thì hỏi đúng như vậy, lưu xong thì thôi hỏi", async () => {
    const { shop, host, click, edit, fill, save } = await open();
    await edit("Bạc xỉu");
    await fill("Tên món", "Bạc xỉu đá");
    const release = shop.hold("updateProduct");
    await save();
    await click("Đăng xuất");
    const dialog = await screen.findByRole("alertdialog", { name: "Rời đi khi đang lưu?" });
    expect(dialog).toHaveTextContent("Rời đi lúc này thì không biết đã lưu được chưa.");
    expect(within(dialog).getByRole("button", { name: "Vẫn rời đi" })).toBeInTheDocument();
    release();
    await screen.findByText("Đã lưu Bạc xỉu đá");
    await waitFor(() => expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument());
    expect(host.state.staff).not.toBeNull();

    await edit("Bạc xỉu đá");
    await fill("Tên món", "Khác");
    await click("Đăng xuất");
    expect(screen.getByRole("alertdialog", { name: "Bỏ thay đổi của Bạc xỉu đá?" })).toBeInTheDocument();
    await click("Bỏ thay đổi");
    await waitFor(() => expect(host.state.staff).toBeNull());
  });
});
