import { act, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import { FakeHost } from "@/test/host";
import { failure, offline } from "@/test/server";
import { calls, fakeClock, missing, settle, staleText, wait } from "@/test/list";
import { field, open, row, rows, sample, show } from "./testing";

fakeClock();

const busy = () => failure(503, "unavailable", "Máy chủ bận");

describe("danh sách nhân viên", () => {
  test("người đã khóa nằm trong nhóm riêng ở cuối", async () => {
    const shop = sample();
    shop.person("an", "An", ["barista"], false);
    await open(shop);
    expect(rows()).toEqual(["Đang làm việc (2)", "Chủ Quán", "Lan Anh", "Đã khóa (1)", "An, đã khóa"]);
    expect(within(row("Lan Anh")).getByText("Thu ngân")).toBeInTheDocument();
    expect(within(row("Lan Anh")).getByText("Đang làm việc")).toBeInTheDocument();
    expect(within(row("An, đã khóa")).getByText("Đã khóa")).toBeInTheDocument();
  });

  test("tìm theo tên hoặc tên đăng nhập, không cần dấu", async () => {
    const shop = sample();
    shop.person("dung", "Đặng Dũng", ["barista"]);
    const { click, fill } = await open(shop);
    expect(field("Tìm nhân viên")).toHaveAttribute("placeholder", "Tên hoặc tên đăng nhập");
    for (const [query, name] of [
      ["dang dung", "Đặng Dũng"],
      ["ĐẶNG", "Đặng Dũng"],
      ["đặng dũng".normalize("NFD"), "Đặng Dũng"],
      ["quan", "Chủ Quán"],
      ["chu", "Chủ Quán"],
    ] as const) {
      await fill("Tìm nhân viên", query);
      expect(rows()).toEqual(["Đang làm việc (1)", name]);
    }
    await fill("Tìm nhân viên", "khong co ai");
    expect(screen.getByText("Không tìm thấy nhân viên nào")).toBeInTheDocument();
    await click("Xóa tìm kiếm");
    expect(row("Lan Anh")).toBeInTheDocument();
    expect(field("Tìm nhân viên")).toHaveFocus();
  });

  test("bàn phím đi tiếp được trong bảng khi khung đang mở, Enter vào ô đầu tiên", async () => {
    const shop = sample();
    shop.person("minh", "Minh", ["barista"]);
    const { user, click } = await open(shop);
    await click("Chủ Quán", "row");
    await user.keyboard("{ArrowDown}");
    expect(field("Tên hiển thị")).toHaveValue("Lan Anh");
    await user.keyboard("{ArrowDown}");
    expect(field("Tên hiển thị")).toHaveValue("Minh");
    await user.keyboard("{Enter}");
    expect(field("Tên hiển thị")).toHaveFocus();
    await click("Đóng");
    expect(row("Minh")).toHaveFocus();
  });

  test("ô tìm làm bảng biến mất thì đóng khung đưa focus về nút thêm", async () => {
    const { click, openRow, fill } = await open();
    await openRow("Lan Anh");
    await fill("Tìm nhân viên", "khong co ai");
    await click("Đóng");
    expect(screen.getByRole("button", { name: "Thêm nhân viên" })).toHaveFocus();
  });

  test("khung chi tiết đang mở thì Lưu là nút chính duy nhất", async () => {
    const { openRow } = await open();
    const add = () => screen.getByRole("button", { name: "Thêm nhân viên" }).className;
    const primary = add();
    await openRow("Lan Anh");
    expect(add()).not.toBe(primary);
    expect(screen.getByRole("button", { name: "Lưu" }).className).toBe(primary);
  });

  test("chưa có ai", async () => {
    const shop = sample();
    shop.fail("listStaff", () => Response.json({ staff: [] }));
    const { click } = await show(shop);
    await screen.findByText("Chưa có nhân viên");
    await click("Thêm nhân viên đầu tiên");
    expect(field("Tên hiển thị")).toHaveFocus();
  });
});

describe("tải danh sách", () => {
  test("đang tải, lỗi, rồi tự tải lại dù vẫn còn mạng", async () => {
    const shop = sample();
    shop.fail("listStaff", offline);
    const release = shop.hold("listStaff");
    await show(shop);
    await screen.findByText("Đang tải");
    release();
    await screen.findByText("Không kết nối được máy chủ. Hãy kiểm tra mạng rồi thử lại.");
    shop.fail("listStaff", null);
    await wait();
    expect(row("Lan Anh")).toBeInTheDocument();
  });

  test("mất mạng thật thì chờ, có mạng lại thì tải ngay", async () => {
    const shop = sample();
    shop.fail("listStaff", offline);
    FakeHost.current.state.online = false;
    const { host } = await show(shop);
    await screen.findByRole("button", { name: "Thử lại" });
    await wait();
    await calls(shop, "listStaff", 1);
    shop.fail("listStaff", null);
    act(() => void host.set({ online: true }));
    expect(await screen.findByRole("row", { name: "Lan Anh" })).toBeInTheDocument();
  });

  test("tự tải lại không khóa nút Thử lại và không lấy mất focus", async () => {
    const { shop, openRow } = await open();
    shop.fail("listStaff", offline);
    await openRow("Lan Anh");
    await screen.findByText(staleText);
    const retry = screen.getByRole("button", { name: "Thử lại" });
    act(() => retry.focus());
    await wait();
    expect(shop.of("listStaff").length).toBeGreaterThan(2);
    expect(retry).toHaveFocus();
    expect(retry).not.toHaveAttribute("aria-disabled");
  });

  test("mất quyền khi màn đang mở: màn tự đóng, nói vì sao, và không tải nữa", async () => {
    const { shop, click } = await open();
    shop.setRoles("chu", ["cashier"]);
    await click("Lan Anh", "row");
    await screen.findByText("Bạn không còn quyền dùng màn Nhân viên, nên màn đó đã đóng.");
    expect(screen.getByRole("heading", { name: "Nội dung khác" })).toBeInTheDocument();
    const before = shop.of("listStaff").length;
    await wait();
    await calls(shop, "listStaff", before);
  });

  test("bị từ chối mà chưa đọc được quyền mới thì cũng không tải theo nhịp", async () => {
    const shop = sample();
    shop.fail("listStaff", () => failure(403, "forbidden", "Bạn không có quyền"));
    await show(shop);
    await screen.findByRole("button", { name: "Thử lại" });
    await wait();
    expect(await calls(shop, "listStaff", 1)).toHaveLength(1);
  });

  test.each(["rời màn", "đăng xuất", "người khác đăng nhập"])("%s thì thôi tự tải lại", async (how) => {
    const shop = sample();
    shop.fail("listStaff", busy);
    const { host, click } = await show(shop);
    await screen.findByText("Máy chủ bận");
    if (how === "rời màn") await click("Màn khác");
    else if (how === "đăng xuất") await click("Đăng xuất");
    else
      act(() => void host.signIn({ id: "id-lan", username: "lan", display_name: "Lan", roles: [], permissions: [] }));
    await settle();
    const before = shop.of("listStaff").length;
    await wait();
    expect(await calls(shop, "listStaff", before)).toHaveLength(before);
  });

  test("mở lại nhiều lần thì vẫn chỉ có một nhịp tải lại", async () => {
    const shop = sample();
    shop.fail("listStaff", busy);
    const { click } = await show(shop);
    for (let i = 0; i < 5; i++) {
      await screen.findByText("Máy chủ bận");
      await click("Màn khác");
      await click("Nhân viên");
    }
    await screen.findByText("Máy chủ bận");
    const before = shop.of("listStaff").length;
    await wait();
    const more = shop.of("listStaff").length - before;
    expect(more).toBeGreaterThanOrEqual(2);
    expect(more).toBeLessThanOrEqual(3);
    await waitFor(() => missing(staleText));
  });
});
