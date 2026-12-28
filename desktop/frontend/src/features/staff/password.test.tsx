import { screen, waitFor } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import { failure, offline } from "@/test/server";
import { calls, fakeClock, missing } from "@/test/list";
import { field, open, sample } from "./testing";

fakeClock();

const next = "mat-khau-moi";
const broken = () => failure(500, "internal", "Máy chủ đang gặp sự cố.");
const lost: [string, () => Response][] = [
  ["mất trả lời", offline],
  ["server lỗi giữa chừng", broken],
];

/** Mở khung đặt lại mật khẩu của một người và gõ mật khẩu mới. */
async function openReset(name = "Lan Anh", shop = sample()) {
  const view = await open(shop);
  await view.openRow(name);
  await view.click("Đặt lại mật khẩu");
  await view.fill("Mật khẩu mới", next);
  return view;
}

describe("đặt lại mật khẩu cho người khác", () => {
  test("nói hậu quả, kiểm tra, gửi rồi quay về khung sửa", async () => {
    const { shop, click, fill } = await openReset();
    expect(
      screen.getByText("Lan Anh (lan) sẽ bị đăng xuất trên mọi máy và phải nhận mật khẩu mới từ bạn."),
    ).toBeInTheDocument();
    await fill("Mật khẩu mới", "ngan");
    await click("Đặt lại mật khẩu");
    expect(field("Mật khẩu mới")).toHaveAccessibleDescription("Từ 10 đến 128 ký tự Mật khẩu cần ít nhất 10 ký tự");
    expect(field("Mật khẩu mới")).toHaveFocus();
    expect(shop.of("resetStaffPassword")).toHaveLength(0);
    await fill("Mật khẩu mới", next);
    await click("Đặt lại mật khẩu");
    await screen.findByText("Đã đặt lại mật khẩu của Lan Anh");
    await calls(shop, "resetStaffPassword", 1);
    expect(shop.of("resetStaffPassword")[0]).toMatchObject({ id: "id-lan", body: { password: next } });
    expect(screen.getByRole("heading", { name: "Sửa nhân viên" })).toBeInTheDocument();
  });

  test("người đang bị khóa thì nói đặt lại xong vẫn khóa", async () => {
    const shop = sample();
    shop.setActive("lan", false);
    const { click } = await openReset("Lan Anh, đã khóa", shop);
    expect(screen.getByText(/^Lan Anh \(lan\) đang bị khóa\./)).toBeInTheDocument();
    await click("Đặt lại mật khẩu");
    await screen.findByText("Đã đặt lại mật khẩu của Lan Anh");
    expect(screen.getByText("Tài khoản vẫn khóa.")).toBeInTheDocument();
  });

  test.each(lost)("%s là chưa rõ: bấm lại với đúng mật khẩu đó", async (_, answer) => {
    const { shop, user, click } = await openReset();
    shop.fail("resetStaffPassword", answer);
    await click("Đặt lại mật khẩu");
    await screen.findByText("Chưa rõ đã đặt lại hay chưa. Bấm Đặt lại mật khẩu lần nữa với đúng mật khẩu này.");
    missing(/^Đã đặt lại/);
    await waitFor(() => expect(screen.getByRole("button", { name: "Đặt lại mật khẩu" })).toHaveFocus());
    shop.fail("resetStaffPassword", null);
    await user.keyboard("{Enter}");
    await screen.findByText("Đã đặt lại mật khẩu của Lan Anh");
    expect((await calls(shop, "resetStaffPassword", 2))[1]).toEqual({ password: next });
  });

  test("server từ chối thì hiện đúng câu của server, không báo thành công", async () => {
    const { shop, click } = await openReset();
    shop.fail("resetStaffPassword", () => failure(404, "not_found", "Không tìm thấy nhân viên"));
    await click("Đặt lại mật khẩu");
    expect(await screen.findByText("Không tìm thấy nhân viên")).toBeInTheDocument();
    missing(/^Đã đặt lại/);
    expect(field("Mật khẩu mới")).toHaveValue(next);
  });
});

describe("đổi mật khẩu của mình", () => {
  async function openChange() {
    const view = await open();
    await view.openRow("Chủ Quán");
    expect(screen.queryByRole("button", { name: "Đặt lại mật khẩu" })).not.toBeInTheDocument();
    await view.click("Đổi mật khẩu");
    await view.fill("Mật khẩu hiện tại", "mat-khau-cu");
    await view.fill("Mật khẩu mới", next);
    return view;
  }
  const wrong = () => failure(401, "invalid_credentials", "Mật khẩu hiện tại không đúng", "current_password");

  test("sai mật khẩu hiện tại thì báo ở ô đó; đúng thì đổi và không mất phiên", async () => {
    const { shop, host, click } = await openChange();
    shop.fail("changeMyPassword", wrong);
    await click("Đổi mật khẩu");
    await screen.findByText("Mật khẩu hiện tại không đúng");
    await waitFor(() => expect(field("Mật khẩu hiện tại")).toHaveFocus());
    shop.fail("changeMyPassword", null);
    await click("Đổi mật khẩu");
    await screen.findByText("Đã đổi mật khẩu");
    expect((await calls(shop, "changeMyPassword", 2))[1]).toEqual({
      current_password: "mat-khau-cu",
      new_password: next,
    });
    expect(shop.of("resetStaffPassword")).toHaveLength(0);
    expect(host.state.needs_login).toBe(false);
  });

  test.each(lost)("%s: mật khẩu có thể đã đổi, và lần sau báo sai thì nói vì sao", async (_, answer) => {
    const { shop, click } = await openChange();
    shop.fail("changeMyPassword", answer);
    await click("Đổi mật khẩu");
    await screen.findByText(
      "Có thể mật khẩu đã đổi. Nếu bấm lại mà báo sai mật khẩu hiện tại thì mật khẩu mới đã dùng được.",
    );
    missing("Đã đổi mật khẩu");
    shop.fail("changeMyPassword", wrong);
    await click("Đổi mật khẩu");
    expect(
      await screen.findByText(
        "Mật khẩu hiện tại không đúng. Có thể lần trước đã đổi xong và mật khẩu mới đã dùng được.",
      ),
    ).toBeInTheDocument();
  });
});
