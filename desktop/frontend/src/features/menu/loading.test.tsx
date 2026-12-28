import { act, screen } from "@testing-library/react";
import { describe, expect, test, vi } from "vitest";
import { refreshSession } from "@/platform/session";
import { FakeHost } from "@/test/host";
import { renderScreen } from "@/test/render";
import { offline } from "@/test/server";
import { Shop } from "@/test/shop";
import menuScreen from "./screen";
import { calls, missing, settle, staleText, fakeClock } from "@/test/list";
import { broken, conflict, open, sample, soldOut } from "./testing";

fakeClock();

describe("tải danh sách", () => {
  test("đang tải, lỗi, tải lại, rồi trống", async () => {
    const shop = new Shop();
    const me = shop.person("lan", "Lan", ["manager"]);
    shop.install();
    const release = shop.hold("getMenu");
    shop.fail("getMenu", offline);
    const { user } = await renderScreen(menuScreen, me.permissions);
    await screen.findByText("Đang tải");
    release();
    await screen.findByText("Không kết nối được máy chủ. Hãy kiểm tra mạng rồi thử lại.");
    shop.fail("getMenu", broken);
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    await screen.findByText("Máy chủ đang gặp sự cố.");
    shop.fail("getMenu", null);
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    await screen.findByText("Chưa có danh mục");
    await user.click(screen.getByRole("tab", { name: "Nhóm tùy chọn" }));
    expect(screen.getByText("Chưa có nhóm tùy chọn")).toBeInTheDocument();
    expect(screen.getByText("Ví dụ: Đường, đá, topping")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Thêm nhóm" }));
    expect(screen.getByRole("heading", { name: "Nhóm mới" })).toBeInTheDocument();
  });

  test("có danh mục mà chưa có món thì mời thêm món; người không được sửa thì không có nút", async () => {
    const shop = new Shop();
    shop.menu.category("Cà phê");
    const me = shop.person("lan", "Lan", ["manager"]);
    shop.install();
    await renderScreen(menuScreen, me.permissions);
    await screen.findByText("Chưa có món");
    expect(screen.getAllByRole("button", { name: "Thêm món" })).toHaveLength(1);
    shop.setRoles("lan", ["cashier"]);
    await act(refreshSession);
    expect(screen.queryByRole("button", { name: "Thêm món" })).not.toBeInTheDocument();
  });

  test("lần tải đầu lỗi thì tự tải lại mà không lấy mất focus của nút Thử lại", async () => {
    const shop = sample();
    const me = shop.person("lan", "Lan", ["barista"]);
    shop.install();
    shop.fail("getMenu", offline);
    await renderScreen(menuScreen, me.permissions);
    const retry = await screen.findByRole("button", { name: "Thử lại" });
    act(() => retry.focus());
    await act(() => vi.advanceTimersByTimeAsync(5000));
    await calls(shop, "getMenu", 2);
    await settle();
    expect(retry).toHaveFocus();
    act(() => void FakeHost.current.set({ online: false }));
    shop.fail("getMenu", null);
    act(() => void FakeHost.current.set({ online: true }));
    await screen.findByRole("row", { name: "Bạc xỉu" });
  });

  test("tự tải lại không khóa nút Thử lại; người dùng bấm thì nút báo đang tải", async () => {
    const { shop, user } = await open();
    shop.fail("setProductAvailability", offline);
    shop.fail("getMenu", offline);
    await user.click(soldOut("Đen đá"));
    await screen.findByText(staleText);
    const retry = screen.getByRole("button", { name: "Thử lại" });
    act(() => retry.focus());
    let release = shop.hold("getMenu");
    await act(() => vi.advanceTimersByTimeAsync(5000));
    await calls(shop, "getMenu", 3);
    expect(retry).not.toHaveAttribute("aria-disabled");
    release();
    await settle();
    expect(retry).toHaveFocus();
    release = shop.hold("getMenu");
    await user.keyboard("{Enter}");
    await screen.findByRole("button", { name: "Đang tải…" });
    release();
    await screen.findByRole("button", { name: "Thử lại" });
    expect(retry).toHaveFocus();
  });

  test("lần tải bị lần mới hơn thay thì không báo là danh sách đã cũ", async () => {
    const { shop, user, saveOther } = await open();
    const first = shop.hold("getMenu");
    await saveOther();
    await calls(shop, "getMenu", 2);
    const second = shop.hold("getMenu");
    shop.fail("setProductAvailability", broken);
    await user.click(soldOut("Đen đá"));
    await calls(shop, "getMenu", 3);
    expect(screen.queryByText(staleText)).not.toBeInTheDocument();
    first();
    await settle();
    expect(screen.queryByText(staleText)).not.toBeInTheDocument();
    second();
    await settle();
    expect(screen.queryByText(staleText)).not.toBeInTheDocument();
  });

  test("chỉ lần tải mới nhất được hiện, kể cả khi lần cũ trả lời sau", async () => {
    const { shop, click, edit, fill, save, saveOther } = await open();
    Object.assign(shop.menu.products[2] ?? {}, { name: "Bản cũ" });
    const first = shop.hold("getMenu");
    await saveOther();
    await calls(shop, "getMenu", 2);
    Object.assign(shop.menu.products[2] ?? {}, { name: "Bản mới" });
    const second = shop.hold("getMenu");
    await edit("Đen đá");
    await fill("Mô tả", "Đậm");
    await save();
    await calls(shop, "getMenu", 3);
    first();
    await settle();
    missing("Bản cũ");
    second();
    await screen.findByRole("row", { name: "Bản mới" });

    // "Tải bản mới" cũng bỏ lần tải đang chạy.
    await edit("Đen đá");
    await fill("Mô tả", "Rất đậm");
    Object.assign(shop.menu.products[2] ?? {}, { name: "Bản cũ" });
    shop.fail("updateProduct", conflict);
    const third = shop.hold("getMenu");
    await save();
    await screen.findByText(/vừa được người khác sửa/);
    Object.assign(shop.menu.products[2] ?? {}, { name: "Bản mới nhất" });
    const fourth = shop.hold("getMenu");
    await click("Tải bản mới");
    await calls(shop, "getMenu", 5);
    fourth();
    await screen.findByRole("row", { name: "Bản mới nhất" });
    third();
    await settle();
    expect(screen.queryByText("Bản cũ")).not.toBeInTheDocument();
  });
});
