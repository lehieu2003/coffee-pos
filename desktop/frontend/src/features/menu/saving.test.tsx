import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import { failure, offline } from "@/test/server";
import { calls, missing, settle, staleText, fakeClock } from "@/test/list";
import { broken, conflict, field, open } from "./testing";

fakeClock();

describe("lỗi của server", () => {
  test("xung đột: giữ nội dung, tải bản mới khi người dùng muốn, tải lỗi thì nội dung còn nguyên", async () => {
    const { shop, click, edit, fill, save } = await open();
    await edit("Bạc xỉu");
    await fill("Tên món", "Bạc xỉu đá");
    Object.assign(shop.menu.products[0] ?? {}, { version: 5, name: "Bạc xỉu nóng" });
    await save();
    await screen.findByText("Món này vừa được người khác sửa. Tải bản mới sẽ bỏ nội dung đang nhập.");
    // Danh sách cũng có bản mới.
    await screen.findByRole("row", { name: "Bạc xỉu nóng" });
    expect(field("Tên món")).toHaveValue("Bạc xỉu đá");

    shop.fail("getMenu", offline);
    await click("Tải bản mới");
    await screen.findByText("Không kết nối được máy chủ. Hãy kiểm tra mạng rồi thử lại.");
    expect(field("Tên món")).toHaveValue("Bạc xỉu đá");
    shop.fail("getMenu", null);
    await click("Tải bản mới");
    await waitFor(() => expect(field("Tên món")).toHaveValue("Bạc xỉu nóng"));
    missing(/vừa được người khác sửa/);
    await fill("Tên món", "Bạc xỉu đá");
    await save();
    expect((await calls(shop, "updateProduct", 2))[1]).toMatchObject({ version: 5, name: "Bạc xỉu đá" });
  });

  test("lưu lại sau xung đột vẫn gửi version cũ, không ghi đè bản của người khác", async () => {
    const { shop, click, edit, fill, save } = await open();
    await edit("Bạc xỉu");
    await fill("Mô tả", "Ít sữa");
    Object.assign(shop.menu.products[0] ?? {}, { version: 5, name: "Bạc xỉu nóng" });
    await save();
    await screen.findByRole("row", { name: "Bạc xỉu nóng" });
    await save();
    expect((await calls(shop, "updateProduct", 2))[1]).toMatchObject({ version: 4 });
    await settle();
    await click("Đóng");
    await click("Bỏ thay đổi");
    await edit("Bạc xỉu nóng");
    await fill("Mô tả", "Ít sữa");
    await save();
    await screen.findByText("Đã lưu Bạc xỉu nóng");
  });

  test("món không còn: danh sách tải lại, nội dung còn nguyên, bản mới thì không có", async () => {
    const { shop, click, edit, fill, save } = await open();
    await edit("Bạc xỉu");
    await fill("Mô tả", "Ít sữa");
    shop.menu.products.shift();
    await save();
    await screen.findByText("2 món");
    expect(field("Mô tả")).toHaveValue("Ít sữa");
    shop.fail("updateProduct", conflict);
    await save();
    await click(await screen.findByRole("button", { name: "Tải bản mới" }).then(() => "Tải bản mới"));
    await screen.findByText("Món này không còn trên máy chủ.");
    expect(field("Mô tả")).toHaveValue("Ít sữa");
  });

  test("lỗi có tên trường thì hiện ở đúng ô và focus ở đó", async () => {
    const { shop, click, edit, editGroup, fill, save } = await open();
    await edit("Bạc xỉu");
    await fill("Mô tả", "Ít sữa");
    for (const [path, name, role] of [
      ["name", "Tên món", "textbox"],
      ["category_id", "Danh mục", "combobox"],
      ["description", "Mô tả", "textbox"],
      ["variants[1].price", "Giá size 2", "textbox"],
      ["variants[0].name", "Tên size 1", "textbox"],
      ["variants[1].id", "Tên size 2", "textbox"],
    ] as const) {
      shop.fail("updateProduct", () => failure(400, "invalid_request", `Lỗi ở ${path}`, path));
      await save();
      await screen.findByText(`Lỗi ở ${path}`);
      const control = screen.getByRole(role, { name });
      expect(control).toHaveAccessibleDescription(`Lỗi ở ${path}`);
      await waitFor(() => expect(control).toHaveFocus());
    }
    for (const path of ["variants", "modifier_group_ids", "position", undefined]) {
      shop.fail("updateProduct", () => failure(400, "invalid_request", `Lỗi chung ${path}`, path));
      await save();
      await screen.findByText(`Lỗi chung ${path}`);
    }
    await click("Đóng");
    await click("Bỏ thay đổi");
    await editGroup("Topping");
    await fill("Chọn nhiều nhất", "2");
    shop.fail("updateModifierGroup", () => failure(400, "invalid_request", "Tên bị trùng", "modifiers[0].name"));
    await save();
    await waitFor(() => expect(field("Tên tùy chọn 1")).toHaveFocus());
    expect(field("Tên tùy chọn 1")).toHaveAccessibleDescription("Tên bị trùng");
  });

  test.each([
    ["mất trả lời", offline],
    ["server lỗi giữa chừng", broken],
    ["503", () => failure(503, "unavailable", "Máy chủ đang bận")],
  ])("%s khi lưu là chưa rõ: nói vậy, đọc lại, và xung đột sau đó có thể do chính mình", async (_, answer) => {
    const { shop, edit, fill, save } = await open();
    await edit("Bạc xỉu");
    await fill("Tên món", "Bạc xỉu đá");
    shop.fail("updateProduct", answer);
    await save();
    await screen.findByText("Máy chủ chưa xác nhận nên chưa chắc đã lưu. Hãy kiểm tra mạng rồi bấm Lưu lại.");
    expect(screen.getByRole("button", { name: "Lưu" })).toHaveFocus();
    await calls(shop, "getMenu", 2);
    shop.fail("updateProduct", conflict);
    await save();
    await screen.findByText(/^Món này đã thay đổi, có thể do lần lưu trước của bạn\./);
    expect(field("Tên món")).toHaveValue("Bạc xỉu đá");
  });

  test("mất trả lời mà danh sách cũng không đọc lại được thì báo danh sách có thể đã cũ", async () => {
    const { shop, edit, fill, save } = await open();
    await edit("Bạc xỉu");
    await fill("Tên món", "Bạc xỉu đá");
    shop.fail("updateProduct", offline);
    shop.fail("getMenu", offline);
    await save();
    expect(await screen.findByText(staleText)).toBeInTheDocument();
    await calls(shop, "getMenu", 2);
  });

  test("thêm món mất trả lời rồi lưu lại bị trùng tên: nói có thể lần trước đã xong", async () => {
    const { shop, click, fill, choose, save } = await open();
    await click("Thêm món");
    await fill("Tên món", "Cà phê muối");
    await choose("Danh mục", "Cà phê");
    await fill("Tên size 1", "M");
    await fill("Giá size 1", "39.000");
    shop.loseAnswer("createProduct", offline);
    await save();
    await screen.findByText(/chưa chắc đã lưu/);
    await save();
    await screen.findByText("Tên này đã có, có thể lần lưu trước đã xong. Hãy xem lại danh sách.");
    await screen.findByText("4 món");
    expect(field("Tên món")).toHaveFocus();
    expect(field("Tên món")).toHaveValue("Cà phê muối");
  });

  test("trùng tên bình thường thì không nói về lần lưu trước", async () => {
    const { click, fill, save } = await open();
    await click("Thêm danh mục");
    await fill("Tên danh mục", "Trà");
    await save();
    expect(await screen.findByText("Tên đã có")).toBeInTheDocument();
    missing(/lần lưu trước/);
  });

  test("đổi tên thành size hoặc tùy chọn đã bỏ: chỉ cách làm, vì form không hiện dòng đó", async () => {
    const { click, edit, editGroup, fill, save } = await open();
    await edit("Bạc xỉu");
    await fill("Tên size 2", " xl ");
    await save();
    await screen.findByText('Size "xl" đã ngừng bán. Hãy bỏ dòng này rồi thêm size mới tên "xl"');
    expect(field("Tên size 2")).toHaveFocus();
    await fill("Tên size 2", "m");
    await save();
    await screen.findByText("Tên bị trùng");
    missing(/đã ngừng bán/);
    await click("Đóng");
    await click("Bỏ thay đổi");
    await editGroup("Topping");
    await fill("Tên tùy chọn 1", "Kem cheese");
    await save();
    expect(
      await screen.findByText(
        'Tùy chọn "Kem cheese" đã ngừng dùng. Hãy bỏ dòng này rồi thêm tùy chọn mới tên "Kem cheese"',
      ),
    ).toBeInTheDocument();
  });

  test("lưu xong mà tải lại lỗi: báo đã lưu, danh sách có kết quả của lần lưu", async () => {
    const { shop, click, edit, fill, save } = await open();
    await edit("Bạc xỉu");
    await fill("Tên món", "Bạc xỉu đá");
    shop.fail("getMenu", offline);
    await save();
    await screen.findByText("Đã lưu Bạc xỉu đá");
    missing("Sửa món");
    await screen.findByText(staleText);
    expect(screen.getByRole("row", { name: "Bạc xỉu đá" })).toBeInTheDocument();
    await calls(shop, "updateProduct", 1);
    shop.fail("getMenu", null);
    await click("Thử lại");
    await waitFor(() => missing(staleText));
    expect(screen.getByRole("row", { name: "Bạc xỉu đá" })).toBeInTheDocument();
  });

  test("bấm Lưu nhiều lần chỉ gửi một lần, và form khóa đến khi xong", async () => {
    const { shop, user, click, edit, fill } = await open();
    await edit("Bạc xỉu");
    await fill("Tên món", "Bạc xỉu đá");
    const release = shop.hold("updateProduct");
    await user.keyboard("{Enter}{Enter}");
    const busy = await screen.findByRole("button", { name: "Đang lưu…" });
    expect(busy).toHaveAttribute("aria-disabled", "true");
    await user.click(busy);
    await click("Hủy");
    await click("Đóng");
    await click("Đen đá", "row");
    await user.type(field("Tên món"), "x");
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(field("Tên món")).toHaveValue("Bạc xỉu đá");
    expect(screen.getByRole("checkbox", { name: "Đang bán" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Thêm size" })).toBeDisabled();
    release();
    await screen.findByText("Đã lưu Bạc xỉu đá");
    await calls(shop, "updateProduct", 1);
  });

  test("hết phiên lúc lưu: đăng nhập lại thì gửi lại đúng nội dung và form còn nguyên", async () => {
    const { shop, host, user, edit, fill, save } = await open();
    await edit("Bạc xỉu");
    await fill("Tên món", "Bạc xỉu đá");
    // Phiên hết hạn ở server; trang chỉ biết khi yêu cầu bị từ chối.
    host.live = false;
    host.state = { ...host.state, seq: host.state.seq + 1, needs_login: true };
    await save();
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Mật khẩu"), "dung");
    expect(shop.of("updateProduct")).toHaveLength(0);
    const release = shop.hold("updateProduct");
    await user.click(within(dialog).getByRole("button", { name: "Đăng nhập" }));
    await calls(shop, "updateProduct", 1);
    await waitFor(() => expect(field("Tên món")).toHaveValue("Bạc xỉu đá"));
    release();
    await screen.findByText("Đã lưu Bạc xỉu đá");
    await calls(shop, "updateProduct", 1);
    missing("Sửa món");
  });
});
