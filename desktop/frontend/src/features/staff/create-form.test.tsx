import { screen, waitFor } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import type { Schemas } from "@/platform/api";
import { offline } from "@/test/server";
import { calls, fakeClock, missing, staleText } from "@/test/list";
import { box, field, open, row, sample, show } from "./testing";

fakeClock();

describe("thêm nhân viên", () => {
  test("gửi đủ nội dung, form đóng, focus về nút thêm", async () => {
    const { shop, click, fillNew, toggle, save } = await open();
    await click("Thêm nhân viên");
    expect(field("Tên hiển thị")).toHaveFocus();
    await click("Đóng");
    expect(screen.getByRole("button", { name: "Thêm nhân viên" })).toHaveFocus();
    await fillNew();
    await toggle("Giao đồ");
    await save();
    await screen.findByText("Đã thêm Bình");
    expect(await calls(shop, "createStaff", 1)).toEqual([
      { display_name: "Bình", username: "binh", password: "mat-khau-moi", roles: ["cashier", "server"] },
    ]);
    expect(row("Bình")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Lưu" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Thêm nhân viên" })).toHaveFocus();
  });

  test("bấm Lưu nhiều lần chỉ gửi một lần, và không rời form được đến khi xong", async () => {
    const { shop, user, click, fillNew } = await open();
    await fillNew();
    const release = shop.hold("createStaff");
    await user.type(field("Tên hiển thị"), "{Enter}{Enter}");
    await user.click(await screen.findByRole("button", { name: "Đang lưu…" }));
    await click("Đóng");
    await click("Lan Anh", "row");
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(field("Tên hiển thị")).toHaveValue("Bình");
    release();
    await screen.findByText("Đã thêm Bình");
    await calls(shop, "createStaff", 1);
  });

  test("lưu xong mà tải lại lỗi thì vẫn là đã lưu; lỗi chỉ nói về danh sách", async () => {
    const { shop, click, fillNew, save } = await open();
    await fillNew();
    shop.fail("listStaff", offline);
    await save();
    await screen.findByText("Đã thêm Bình");
    await screen.findByText(staleText);
    expect(row("Bình")).toBeInTheDocument();
    expect(row("Lan Anh")).toBeInTheDocument();
    await calls(shop, "createStaff", 1);
    await calls(shop, "listStaff", 2);
    shop.fail("listStaff", null);
    await click("Thử lại");
    await waitFor(() => missing(staleText));
  });

  test("trùng tên đăng nhập: lỗi và focus ở đúng ô, nội dung còn nguyên", async () => {
    const { fill, fillNew, save } = await open();
    await fillNew();
    await fill("Tên đăng nhập", "LAN");
    await save();
    await screen.findByText("Tên đăng nhập đã có");
    expect(field("Tên đăng nhập")).toHaveAccessibleDescription(/Tên đăng nhập đã có$/);
    await waitFor(() => expect(field("Tên đăng nhập")).toHaveFocus());
    expect(field("Tên hiển thị")).toHaveValue("Bình");
    expect(field("Tên đăng nhập")).toHaveValue("LAN");
  });

  test("form sai thì không gửi; ô nào cũng báo và focus ở ô sai đầu tiên", async () => {
    const { shop, click, fill, toggle, save } = await open();
    await click("Thêm nhân viên");
    expect(field("Mật khẩu")).toHaveAccessibleDescription("Từ 10 đến 128 ký tự");
    expect(field("Tên đăng nhập")).toHaveAccessibleDescription("2 đến 50 ký tự: chữ không dấu, số, dấu . _ -");
    await save();
    for (const text of ["Nhập tên hiển thị", "Nhập tên đăng nhập", "Nhập mật khẩu", "Chọn ít nhất một vai trò"]) {
      expect(screen.getByText(text)).toBeInTheDocument();
    }
    expect(field("Tên hiển thị")).toHaveFocus();
    await fill("Tên hiển thị", "Bình");
    await fill("Tên đăng nhập", "bình");
    await fill("Mật khẩu", "123456789");
    await save();
    expect(screen.getByText("Chỉ dùng chữ không dấu, số, dấu . _ - và từ 2 đến 50 ký tự")).toBeInTheDocument();
    expect(screen.getByText("Mật khẩu cần ít nhất 10 ký tự")).toBeInTheDocument();
    expect(field("Tên đăng nhập")).toHaveFocus();
    await fill("Tên đăng nhập", "binh");
    await fill("Mật khẩu", "1234567890");
    await save();
    expect(box("Thu ngân")).toHaveFocus();
    expect(box("Thu ngân")).toHaveAccessibleDescription(/Chọn ít nhất một vai trò/);
    // Nằm trên các ô, để cửa sổ thấp không che mất.
    const said = screen.getByText("Chọn ít nhất một vai trò");
    expect(said.compareDocumentPosition(box("Thu ngân"))).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    await toggle("Thu ngân");
    missing("Chọn ít nhất một vai trò");
    expect(shop.of("createStaff")).toHaveLength(0);
  });

  test("rời ô thì kiểm tra, sửa ô thì xóa lỗi, ô trống chờ đến lúc lưu", async () => {
    const { click, fill } = await open();
    const short = "Mật khẩu cần ít nhất 10 ký tự";
    await click("Thêm nhân viên");
    await fill("Mật khẩu", "ngan");
    missing(short);
    await fill("Tên đăng nhập", "b");
    expect(screen.getByText(short)).toBeInTheDocument();
    await fill("Mật khẩu", "nganx");
    missing(short, "Nhập tên hiển thị");
  });

  test("tên đăng nhập được bỏ khoảng trắng hai đầu", async () => {
    const { shop, fill, fillNew, save } = await open();
    await fillNew();
    await fill("Tên đăng nhập", " binh ");
    await save();
    const [body] = await calls<Schemas["StaffCreate"]>(shop, "createStaff", 1);
    expect(body?.username).toBe("binh");
  });

  test("lần lưu trước mất trả lời: lưu lại bị trùng tên thì nói mật khẩu nào có hiệu lực", async () => {
    const { shop, fillNew, save } = await open();
    await fillNew();
    shop.loseAnswer("createStaff", offline);
    await save();
    await screen.findByText("Chưa rõ đã lưu hay chưa. Hãy xem lại danh sách rồi thử lại.");
    await screen.findByRole("row", { name: "Bình" });
    await save();
    await screen.findByText(
      "Tên đăng nhập này đã có, có thể từ lần lưu trước. Khi đó mật khẩu có hiệu lực là của lần lưu trước. Không chắc thì mở người đó trong danh sách rồi đặt lại mật khẩu.",
    );
    expect(field("Tên đăng nhập")).toHaveFocus();
  });

  test("chưa tải được danh sách vẫn thêm được người, và lỗi tải còn đó để thử lại", async () => {
    const shop = sample();
    shop.fail("listStaff", offline);
    const { click, fillNew, save } = await show(shop);
    await screen.findByRole("button", { name: "Thử lại" });
    await fillNew();
    await save();
    await screen.findByText("Đã thêm Bình");
    expect(await screen.findByRole("button", { name: "Thử lại" })).toBeInTheDocument();
    await click("Thêm nhân viên");
    await click("Đóng");
    await calls(shop, "createStaff", 1);
  });

  test("hết phiên lúc lưu: đăng nhập lại thì gửi lại", async () => {
    const { shop, host, user, fillNew, save } = await open();
    await fillNew();
    host.live = false;
    host.state = { ...host.state, seq: host.state.seq + 1, needs_login: true };
    await save();
    const dialog = await screen.findByRole("dialog");
    expect(shop.of("createStaff")).toHaveLength(0);
    await user.keyboard("dung{Enter}");
    await screen.findByText("Đã thêm Bình");
    expect(dialog).not.toBeInTheDocument();
    await calls(shop, "createStaff", 1);
  });

  test("người vừa thêm luôn thấy được, dù đang tìm người khác", async () => {
    const { fill, fillNew, save } = await open();
    await fill("Tìm nhân viên", "khong co ai");
    await fillNew();
    await save();
    expect(await screen.findByRole("row", { name: "Bình" })).toBeInTheDocument();
    expect(field("Tìm nhân viên")).toHaveValue("");
  });
});
