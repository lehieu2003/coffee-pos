import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import { offline } from "@/test/server";
import { calls, fakeClock, missing, reconnect, settle } from "@/test/list";
import { field, open, row, sample } from "./testing";

fakeClock();

const locked = "Lan Anh, đã khóa";

describe("khóa và mở khóa", () => {
  test("hỏi trước cả hai chiều; xong thì focus về hàng và hàng còn được chọn", async () => {
    const { shop, click, openRow } = await open();
    await openRow("Lan Anh");
    await click("Khóa tài khoản");
    expect(screen.getByRole("alertdialog", { name: "Khóa tài khoản Lan Anh (lan)?" })).toHaveTextContent(
      "Lan Anh bị đăng xuất ngay trên mọi máy và không đăng nhập được cho đến khi được mở khóa.",
    );
    await click("Hủy");
    expect(shop.of("updateStaff")).toHaveLength(0);
    await click("Khóa tài khoản");
    await click("Khóa tài khoản");
    await screen.findByText("Đã khóa tài khoản Lan Anh");
    await waitFor(() => expect(row(locked)).toHaveFocus());
    expect(row(locked)).toHaveAttribute("aria-selected", "true");
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    await click("Mở khóa tài khoản");
    expect(screen.getByRole("alertdialog", { name: "Mở khóa tài khoản Lan Anh (lan)?" })).toHaveTextContent(
      "Lan Anh đăng nhập lại được bằng mật khẩu đang có.",
    );
    await click("Mở khóa tài khoản");
    await screen.findByText("Đã mở khóa tài khoản Lan Anh");
    expect(await calls(shop, "updateStaff", 2)).toEqual([{ active: false }, { active: true }]);
  });

  test("khóa không gửi và không xóa tên đang sửa, và không ghi đè vai trò người khác vừa đổi", async () => {
    const { shop, click, openRow, fill, save } = await open();
    await openRow("Lan Anh");
    await fill("Tên hiển thị", "Lan Chi");
    shop.setRoles("lan", ["barista"]);
    await click("Khóa tài khoản");
    await click("Khóa tài khoản");
    await screen.findByRole("row", { name: locked });
    expect(field("Tên hiển thị")).toHaveValue("Lan Chi");
    await settle();
    await save();
    await screen.findByRole("row", { name: "Lan Chi, đã khóa" });
    expect(await calls(shop, "updateStaff", 2)).toEqual([{ active: false }, { display_name: "Lan Chi" }]);
  });

  test("tự khóa mình thì nói rõ hậu quả, rồi đăng xuất", async () => {
    const shop = sample();
    shop.setRoles("lan", ["manager"]);
    const { host, click, openRow } = await open(shop);
    await openRow("Chủ Quán");
    await click("Khóa tài khoản");
    expect(screen.getByRole("alertdialog", { name: "Khóa tài khoản của chính bạn?" })).toHaveTextContent(
      "Bạn bị đăng xuất ngay trên mọi máy, kể cả máy này, và chỉ đăng nhập lại được sau khi một quản lý khác mở khóa.",
    );
    await click("Khóa tài khoản");
    await waitFor(() => expect(host.state.staff).toBeNull());
  });

  test("mất trả lời mà server đã khóa: đọc lại rồi hộp tự đóng và báo đã xong", async () => {
    const { shop, click, openRow } = await open();
    await openRow("Lan Anh");
    await click("Khóa tài khoản");
    shop.loseAnswer("updateStaff", offline);
    const release = shop.hold("listStaff");
    await click("Khóa tài khoản");
    await screen.findByText("Chưa rõ đã khóa hay chưa. Đang đọc lại từ máy chủ; đã xong thì hộp này tự đóng.");
    release();
    await screen.findByText("Đã khóa tài khoản Lan Anh");
    await waitFor(() => expect(row(locked)).toHaveFocus());
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  });

  test("mất trả lời mà server chưa khóa: hộp nói phải bấm lại", async () => {
    const { shop, click, openRow } = await open();
    await openRow("Lan Anh");
    await click("Khóa tài khoản");
    shop.fail("updateStaff", offline);
    await click("Khóa tài khoản");
    await screen.findByText("Máy chủ chưa khóa tài khoản này. Hãy bấm lại.");
    missing("Đã khóa tài khoản Lan Anh");
    shop.fail("updateStaff", null);
    await click("Khóa tài khoản");
    await screen.findByText("Đã khóa tài khoản Lan Anh");
    expect(await calls(shop, "updateStaff", 2)).toHaveLength(2);
  });

  test("server khóa xong muộn, sau lần đọc lại đầu tiên: hộp vẫn tự đóng và báo đã xong", async () => {
    const { shop, click, openRow } = await open();
    await openRow("Lan Anh");
    await click("Khóa tài khoản");
    shop.fail("updateStaff", offline);
    await click("Khóa tài khoản");
    await screen.findByText("Máy chủ chưa khóa tài khoản này. Hãy bấm lại.");
    shop.setActive("lan", false);
    reconnect();
    await screen.findByText("Đã khóa tài khoản Lan Anh");
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    await waitFor(() => expect(row(locked)).toHaveFocus());
    await calls(shop, "updateStaff", 1);
  });

  test("đã hủy hộp thì lần đọc lại sau không báo gì và không lấy focus", async () => {
    const { shop, user, click, openRow } = await open();
    await openRow("Lan Anh");
    await click("Khóa tài khoản");
    shop.fail("updateStaff", offline);
    await click("Khóa tài khoản");
    await screen.findByText("Máy chủ chưa khóa tài khoản này. Hãy bấm lại.");
    await click("Hủy");
    await user.click(field("Tên hiển thị"));
    shop.setActive("lan", false);
    reconnect();
    await screen.findByRole("row", { name: locked });
    missing("Đã khóa tài khoản Lan Anh");
    expect(field("Tên hiển thị")).toHaveFocus();
  });

  test.each(["hai lần", "giữ"])("Enter %s ở hộp khóa thì chỉ khóa, không mở khóa lại", async (how) => {
    const { shop, user, click, openRow } = await open();
    await openRow("Lan Anh");
    await click("Khóa tài khoản");
    await user.tab();
    expect(screen.getByRole("button", { name: "Khóa tài khoản" })).toHaveFocus();
    await user.keyboard("{Enter}");
    await screen.findByText("Đã khóa tài khoản Lan Anh");
    for (let i = 0; i < 5; i++) {
      if (how === "giữ") fireEvent.keyDown(document.activeElement ?? document.body, { key: "Enter", repeat: true });
      else await user.keyboard("{Enter}");
      await settle();
    }
    await calls(shop, "updateStaff", 1);
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  });

  test("giữ Enter đến sau khi khóa xong thì focus vẫn ở hàng", async () => {
    const { user, click, openRow } = await open();
    await openRow("Lan Anh");
    await click("Khóa tài khoản");
    await user.tab();
    await user.keyboard("{Enter}");
    await screen.findByText("Đã khóa tài khoản Lan Anh");
    await settle();
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Enter", repeat: true });
    expect(row(locked)).toHaveFocus();
  });

  test("giữ Enter từ nút mở hộp thì hộp mở ra rồi đứng yên", async () => {
    const shop = sample();
    shop.setActive("lan", false);
    const { user, openRow } = await open(shop);
    await openRow(locked);
    screen.getByRole("button", { name: "Mở khóa tài khoản" }).focus();
    await user.keyboard("{Enter>5/}");
    await settle();
    expect(screen.getByRole("alertdialog", { name: "Mở khóa tài khoản Lan Anh (lan)?" })).toBeInTheDocument();
    expect(shop.of("updateStaff")).toHaveLength(0);
  });
});
