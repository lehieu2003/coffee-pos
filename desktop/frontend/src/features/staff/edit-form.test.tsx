import { screen, waitFor } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import { getSession } from "@/platform/session";
import { failure, offline } from "@/test/server";
import { calls, fakeClock, missing, settle } from "@/test/list";
import { box, field, open, row, sample } from "./testing";

fakeClock();

const broken = () => failure(500, "internal", "Máy chủ đang gặp sự cố.");
const gone = () => failure(404, "not_found", "Không tìm thấy nhân viên");
const unclear = "Chưa rõ đã lưu hay chưa. Hãy xem lại danh sách rồi thử lại.";

describe("sửa nhân viên", () => {
  test("chưa sửa gì thì Lưu chỉ đóng khung; chỉ gửi trường đã sửa", async () => {
    const { shop, openRow, fill, toggle, save } = await open();
    await openRow("Lan Anh");
    await save();
    missing("Sửa nhân viên");
    expect(shop.of("updateStaff")).toHaveLength(0);

    await openRow("Lan Anh");
    await fill("Tên hiển thị", "Lan Chi");
    shop.setActive("lan", false); // Quản lý khác vừa khóa Lan.
    await save();
    await waitFor(() => expect(row("Lan Chi, đã khóa")).toHaveFocus());
    expect(await calls(shop, "updateStaff", 1)).toEqual([{ display_name: "Lan Chi" }]);
    missing("Sửa nhân viên");

    await openRow("Lan Chi, đã khóa");
    await toggle("Pha chế");
    await save();
    expect((await calls(shop, "updateStaff", 2))[1]).toEqual({ roles: ["cashier", "barista"] });
  });

  test("mở khung thì đọc lại: trường chưa sửa theo giá trị mới", async () => {
    const { shop, click } = await open();
    shop.setRoles("lan", ["barista"]);
    await click("Lan Anh", "row");
    await waitFor(() => expect(box("Pha chế")).toBeChecked());
    expect(box("Thu ngân")).not.toBeChecked();
  });

  test("danh sách tải lại giữ trường đang sửa và làm mới trường chưa sửa", async () => {
    const { shop, openRow, toggle, save } = await open();
    await openRow("Lan Anh");
    await toggle("Pha chế");
    // Một lần lưu bị từ chối làm màn đọc lại danh sách.
    shop.fail("updateStaff", gone);
    shop.setRoles("lan", ["server"]);
    await save();
    await waitFor(() => expect(box("Giao đồ")).toBeChecked());
    expect(box("Pha chế")).toBeChecked();
    expect(box("Thu ngân")).not.toBeChecked();
    shop.rename("lan", "Lan Mới");
    await save();
    await waitFor(() => expect(field("Tên hiển thị")).toHaveValue("Lan Mới"));
    shop.fail("updateStaff", null);
    const before = shop.of("updateStaff").length;
    await save();
    await screen.findByText("Đã lưu Lan Mới");
    expect((await calls(shop, "updateStaff", before + 1)).at(-1)).toEqual({ roles: ["barista", "server"] });
  });

  test.each([
    ["mất trả lời", offline],
    ["server lỗi giữa chừng", broken],
    ["503", () => failure(503, "unavailable", "Máy chủ bận")],
  ])("%s khi lưu là chưa rõ: form còn nguyên, focus ở Lưu, lưu lại được", async (_, answer) => {
    const { shop, openRow, fill, save } = await open();
    await openRow("Lan Anh");
    await fill("Tên hiển thị", "Lan Chi");
    shop.fail("updateStaff", answer);
    await save();
    await screen.findByText(unclear);
    expect(field("Tên hiển thị")).toHaveValue("Lan Chi");
    await waitFor(() => expect(screen.getByRole("button", { name: "Lưu" })).toHaveFocus());
    await calls(shop, "listStaff", 3);
    shop.fail("updateStaff", null);
    await save();
    await screen.findByText("Đã lưu Lan Chi");
    missing(unclear);
  });

  test("lưu lỗi rồi đóng và mở lại thì thấy dữ liệu mới", async () => {
    const { shop, click, openRow, fill, save } = await open();
    await openRow("Lan Anh");
    await fill("Tên hiển thị", "Lan Chi");
    shop.setRoles("lan", ["barista"]);
    shop.fail("updateStaff", gone);
    await save();
    await screen.findByText("Không tìm thấy nhân viên");
    await calls(shop, "listStaff", 3);
    await click("Đóng");
    await click("Bỏ thay đổi");
    await click("Lan Anh", "row");
    expect(field("Tên hiển thị")).toHaveValue("Lan Anh");
    expect(box("Pha chế")).toBeChecked();
  });

  test("đang gửi thì mọi ô và nút bị khóa, Enter không gửi lần nữa", async () => {
    const { shop, user, openRow, fill, save } = await open();
    await openRow("Lan Anh");
    await fill("Tên hiển thị", "Lan Chi");
    const release = shop.hold("updateStaff");
    await save();
    await user.type(field("Tên hiển thị"), "x{Enter}");
    expect(field("Tên hiển thị")).toHaveValue("Lan Chi");
    expect(box("Pha chế")).toBeDisabled();
    for (const name of ["Hủy", "Khóa tài khoản", "Đặt lại mật khẩu"]) {
      expect(screen.getByRole("button", { name })).toBeDisabled();
    }
    release();
    await screen.findByText("Đã lưu Lan Chi");
    await calls(shop, "updateStaff", 1);
  });

  test("tự đổi tên thì tên ở thanh bên đổi theo", async () => {
    const { openRow, fill, save } = await open();
    await openRow("Chủ Quán");
    expect(screen.getByRole("heading", { name: "Tài khoản của bạn" })).toBeInTheDocument();
    await fill("Tên hiển thị", "Chủ Mới");
    await save();
    await waitFor(() => expect(getSession().staff?.display_name).toBe("Chủ Mới"));
  });
});

describe("vai trò", () => {
  test("quyền vừa bị người khác thu hồi không được cấp lại, và người dùng được báo", async () => {
    const shop = sample();
    shop.setRoles("lan", ["cashier", "manager"]);
    const { openRow, toggle, save } = await open(shop);
    await openRow("Lan Anh");
    shop.setRoles("lan", ["cashier"]);
    await toggle("Pha chế");
    await save();
    await screen.findByText("Đã lưu Lan Anh");
    expect(await calls(shop, "updateStaff", 1)).toEqual([{ roles: ["cashier", "barista"] }]);
    expect(screen.getByText("Vai trò vừa được người khác đổi, nay là Thu ngân, Pha chế")).toBeInTheDocument();
  });

  test("không ai khác đụng đến vai trò thì không nói gì thêm", async () => {
    const { openRow, toggle, save } = await open();
    await openRow("Lan Anh");
    await toggle("Pha chế");
    await save();
    expect(await screen.findByText("Đã lưu Lan Anh")).toBeInTheDocument();
    missing(/người khác đổi/);
  });

  test("đọc lại lỗi thì chắc chắn chưa ghi, và không gửi", async () => {
    const { shop, openRow, toggle, save } = await open();
    await openRow("Lan Anh");
    await toggle("Pha chế");
    shop.fail("listStaff", offline);
    await save();
    await screen.findByText("Chưa lưu. Không kết nối được máy chủ. Hãy kiểm tra mạng rồi thử lại.");
    expect(shop.of("updateStaff")).toHaveLength(0);
    missing(unclear);
    expect(box("Pha chế")).toBeChecked();
  });

  test("người khác đã làm đúng việc đó rồi thì không gửi", async () => {
    const { shop, openRow, toggle, save } = await open();
    await openRow("Lan Anh");
    await toggle("Pha chế");
    shop.setRoles("lan", ["cashier", "barista"]);
    await save();
    await screen.findByText("Đã lưu Lan Anh");
    expect(shop.of("updateStaff")).toHaveLength(0);
  });

  test("bỏ vai trò cuối vì người khác vừa bỏ các vai trò kia: báo ở ô vai trò, không gửi", async () => {
    const shop = sample();
    shop.setRoles("lan", ["cashier", "barista"]);
    const { openRow, toggle, save } = await open(shop);
    await openRow("Lan Anh");
    await toggle("Thu ngân");
    shop.setRoles("lan", ["cashier"]);
    await save();
    await screen.findByText("Người khác vừa bỏ các vai trò còn lại. Hãy chọn lại vai trò.");
    await waitFor(() => expect(box("Thu ngân")).toHaveFocus());
    expect(shop.of("updateStaff")).toHaveLength(0);
  });

  test("tự bỏ vai trò quản lý thì hỏi trước, rồi màn đóng ngay", async () => {
    const shop = sample();
    shop.setRoles("lan", ["manager"]);
    const { click, openRow, toggle, save } = await open(shop);
    await openRow("Chủ Quán");
    await toggle("Thu ngân");
    await toggle("Quản lý");
    await save();
    expect(screen.getByRole("alertdialog", { name: "Bỏ vai trò quản lý của chính bạn?" })).toHaveTextContent(
      "Chỉ một quản lý khác mới cấp lại được.",
    );
    expect(shop.of("updateStaff")).toHaveLength(0);
    await click("Bỏ vai trò quản lý");
    await screen.findByRole("heading", { name: "Nội dung khác" });
    expect(getSession().staff?.permissions).not.toContain("staff.manage");
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  });

  test("tự bỏ vai trò quản lý mà mất trả lời: vẫn ra đúng trạng thái", async () => {
    const shop = sample();
    shop.setRoles("lan", ["manager"]);
    shop.setRoles("chu", ["cashier", "manager"]);
    const { click, openRow, toggle, save } = await open(shop);
    await openRow("Chủ Quán");
    await toggle("Quản lý");
    await save();
    shop.loseAnswer("updateStaff", offline);
    await click("Bỏ vai trò quản lý");
    await screen.findByText(/^Bạn không còn quyền dùng màn Nhân viên/);
    expect(getSession().staff?.permissions).not.toContain("staff.manage");
    await waitFor(() => expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument());
  });

  test("quản lý cuối cùng: không khóa và không bỏ vai trò được, và nói phải làm gì", async () => {
    const { click, openRow, toggle, save } = await open();
    const said = "Đây là quản lý đang hoạt động cuối cùng. Hãy thêm một quản lý khác trước.";
    await openRow("Chủ Quán");
    await click("Khóa tài khoản");
    await click("Khóa tài khoản");
    expect(await screen.findByRole("alertdialog")).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole("alertdialog")).toHaveTextContent(said));
    await settle();
    await click("Hủy");
    await toggle("Quản lý");
    await toggle("Thu ngân");
    await save();
    await click("Bỏ vai trò quản lý");
    await waitFor(() => expect(screen.getByRole("alertdialog")).toHaveTextContent(said));
  });
});
