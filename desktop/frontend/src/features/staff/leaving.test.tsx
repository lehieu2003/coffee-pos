import { screen, within } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import { fakeClock, settle } from "@/test/list";
import { field, open, sample } from "./testing";

fakeClock();

type View = Awaited<ReturnType<typeof open>>;

const newPerson = "Bỏ nhân viên đang nhập?";
const changing = "Bỏ mật khẩu đang đổi?";
const frames: [string, string, (view: View) => Promise<void>][] = [
  ["thêm: tên", newPerson, ({ click, fill }) => click("Thêm nhân viên").then(() => fill("Tên hiển thị", "Bình"))],
  [
    "thêm: tên đăng nhập",
    newPerson,
    ({ click, fill }) => click("Thêm nhân viên").then(() => fill("Tên đăng nhập", "b")),
  ],
  ["thêm: mật khẩu", newPerson, ({ click, fill }) => click("Thêm nhân viên").then(() => fill("Mật khẩu", "x"))],
  ["thêm: vai trò", newPerson, ({ click, toggle }) => click("Thêm nhân viên").then(() => toggle("Thu ngân"))],
  [
    "sửa vai trò",
    "Bỏ thay đổi của Lan Anh?",
    ({ openRow, toggle }) => openRow("Lan Anh").then(() => toggle("Pha chế")),
  ],
  [
    "đặt lại mật khẩu",
    "Bỏ mật khẩu đang đặt cho Lan Anh (lan)?",
    async ({ openRow, click, fill }) => {
      await openRow("Lan Anh");
      await click("Đặt lại mật khẩu");
      await fill("Mật khẩu mới", "x");
    },
  ],
  ...(["Mật khẩu hiện tại", "Mật khẩu mới"] as const).map((name): (typeof frames)[number] => [
    `đổi mật khẩu: ${name}`,
    changing,
    async ({ openRow, click, fill }) => {
      await openRow("Chủ Quán");
      await click("Đổi mật khẩu");
      await fill(name, "x");
    },
  ]),
];

describe("nội dung chưa lưu", () => {
  test.each(frames)("%s: đóng, đổi màn và Esc đều hỏi", async (_, question, prepare) => {
    const view = await open();
    const { user, click } = view;
    await prepare(view);
    for (const leave of [() => click("Đóng"), () => click("Màn khác"), () => user.keyboard("{Escape}")]) {
      await leave();
      const dialog = await screen.findByRole("alertdialog", { name: question });
      await user.click(within(dialog).getByRole("button", { name: "Hủy" }));
      await settle();
    }
    await click("Đóng");
    await click("Bỏ thay đổi");
    await settle();
    expect(screen.queryByRole("button", { name: "Đóng" })).not.toBeInTheDocument();
  });

  test("chọn người khác, phím mũi tên, thêm và đặt lại mật khẩu đều hỏi, và ở lại thì bảng không đổi hàng", async () => {
    const shop = sample();
    shop.person("minh", "Minh", ["barista"]);
    const { user, click, fill } = await open(shop);
    await click("Lan Anh", "row");
    await click("Minh", "row");
    expect(field("Tên hiển thị")).toHaveValue("Minh");
    await fill("Tên hiển thị", "Minh Anh");
    for (const leave of [
      () => click("Lan Anh", "row"),
      async () => {
        await click("Minh", "row");
        await user.keyboard("{ArrowUp}");
      },
      () => click("Thêm nhân viên"),
      () => click("Đặt lại mật khẩu"),
    ]) {
      await leave();
      expect(screen.getByRole("alertdialog", { name: "Bỏ thay đổi của Minh?" })).toBeInTheDocument();
      await click("Hủy");
      expect(field("Tên hiển thị")).toHaveValue("Minh Anh");
      expect(screen.getByRole("row", { selected: true })).toHaveAccessibleName("Minh");
    }
    await click("Lan Anh", "row");
    await click("Bỏ thay đổi");
    expect(field("Tên hiển thị")).toHaveValue("Lan Anh");
    // Trả lại như cũ thì không còn gì để mất. Dấu tổ hợp và dựng sẵn là một.
    await click("Chủ Quán", "row");
    await user.clear(field("Tên hiển thị"));
    await user.paste(`${"Chủ Quán".normalize("NFD")} `);
    await click("Đóng");
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  });

  test("đang gửi thì đổi màn hỏi bằng câu khác", async () => {
    const { shop, click, openRow, fill, save } = await open();
    await openRow("Lan Anh");
    await fill("Tên hiển thị", "Lan Chi");
    const release = shop.hold("updateStaff");
    await save();
    await click("Màn khác");
    expect(await screen.findByRole("alertdialog", { name: "Rời đi khi đang lưu?" })).toBeInTheDocument();
    release();
    await screen.findByText("Đã lưu Lan Chi");
  });
});
