import { act, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, test, vi } from "vitest";
import { refreshSession } from "@/platform/session";
import { failure, offline } from "@/test/server";
import { calls, missing, settle, fakeClock } from "@/test/list";
import { field, open, sample, soldOut } from "./testing";

fakeClock();

describe("quyền", () => {
  test("pha chế chỉ đổi được hết hàng", async () => {
    const { shop, user, click } = await open(["barista"]);
    missing("Thêm món", "Thêm danh mục", "Trà đào");
    await user.click(screen.getByText("Bạc xỉu"));
    await click("Cà phê");
    missing("Sửa món", "Sửa danh mục", "Lưu");
    await user.click(soldOut("Bạc xỉu"));
    await calls(shop, "setProductAvailability", 1);
    expect(shop.of("setProductAvailability")[0]).toMatchObject({ id: "Bạc xỉu", body: { sold_out: true } });
    await click("Nhóm tùy chọn", "tab");
    expect(screen.queryByRole("button", { name: /nhóm/ })).not.toBeInTheDocument();
    await user.click(soldOut("Trân châu"));
    await calls(shop, "setModifierAvailability", 1);
    expect(shop.of("setModifierAvailability")[0]).toMatchObject({ id: "Topping Trân châu", body: { sold_out: true } });
  });

  test("thu ngân chỉ xem", async () => {
    const shop = sample();
    Object.assign(shop.menu.products[0] ?? {}, { sold_out: true });
    await open(["cashier"], shop);
    expect(within(screen.getByRole("row", { name: "Bạc xỉu" })).getByText("Hết hàng")).toBeInTheDocument();
    expect(screen.queryByRole("switch")).not.toBeInTheDocument();
    missing("Thêm món");
  });

  test("mất quyền quản lý khi đang mở: form đóng, mục ngừng dùng biến mất, công tắc còn", async () => {
    const { shop, edit } = await open();
    await edit("Bạc xỉu");
    shop.setRoles("lan", ["barista"]);
    await act(refreshSession);
    missing("Sửa món", "Thêm món");
    await waitFor(() => missing("Trà đào"));
    expect(soldOut("Bạc xỉu")).toBeInTheDocument();
    // Đọc lại từ server, không chỉ giấu mục mà người này không được thấy.
    await calls(shop, "getMenu", 2);
  });

  test("được cấp quyền quản lý khi đang mở: đọc lại menu và hiện mục ngừng dùng", async () => {
    const { shop } = await open(["barista"]);
    missing("Trà đào", "Thêm món");
    shop.setRoles("lan", ["manager"]);
    await act(refreshSession);
    await screen.findByRole("row", { name: "Trà đào" });
    expect(screen.getByRole("button", { name: "Thêm món" })).toBeInTheDocument();
    await calls(shop, "getMenu", 2);
  });

  test("mất quyền làm form đóng thì bàn phím về nội dung màn, không về đầu trang", async () => {
    const { shop, user, edit } = await open();
    await edit("Bạc xỉu");
    await user.click(field("Tên món"));
    shop.setRoles("lan", ["barista"]);
    await act(refreshSession);
    missing("Sửa món");
    expect(screen.getByRole("main")).toHaveFocus();
  });

  test("mất quyền khi bàn phím đang ở chỗ còn lại thì để yên", async () => {
    const { shop, user, edit } = await open();
    await edit("Bạc xỉu");
    await user.click(field("Tìm món"));
    shop.setRoles("lan", ["barista"]);
    await act(refreshSession);
    missing("Sửa món");
    expect(field("Tìm món")).toHaveFocus();
  });

  test("mất quyền lúc hộp hỏi đang mở thì hộp đóng, không mở form cho pha chế", async () => {
    const { shop, click, edit, fill } = await open();
    await edit("Bạc xỉu");
    await fill("Tên món", "Bạc xỉu đá");
    await click("Đen đá", "row");
    expect(screen.getByRole("alertdialog", { name: "Bỏ thay đổi của Bạc xỉu?" })).toBeInTheDocument();
    shop.setRoles("lan", ["barista"]);
    await act(refreshSession);
    await waitFor(() => expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument());
    await settle();
    missing("Sửa món", "Lưu", "Hủy");
  });

  test("việc lưu bị từ chối vì vừa mất quyền: form đóng và thanh bên nói vì sao", async () => {
    const { shop, edit, fill, save } = await open();
    await edit("Bạc xỉu");
    await fill("Tên món", "Bạc xỉu đá");
    shop.setRoles("lan", ["barista"]);
    await save();
    await screen.findByText(/^Bạn không còn quyền làm việc vừa gửi/);
    await waitFor(() => missing("Sửa món", "Thêm món"));
    expect(screen.getByRole("row", { name: "Bạc xỉu" })).toBeInTheDocument();
  });

  test("tải lại bị từ chối thì không hẹn tải nữa", async () => {
    const { shop, user, host } = await open();
    host.override["Session.Refresh"] = () => host.state;
    shop.fail("getMenu", () => failure(403, "forbidden", "Bạn không có quyền"));
    shop.fail("setProductAvailability", offline);
    await user.click(soldOut("Đen đá"));
    await calls(shop, "getMenu", 2);
    await act(() => vi.advanceTimersByTimeAsync(20_000));
    await calls(shop, "getMenu", 2);
    expect(screen.getByText(/^Chưa tải lại được/)).toBeInTheDocument();
  });
});
