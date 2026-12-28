import { act, screen, waitFor } from "@testing-library/react";
import { describe, expect, test, vi } from "vitest";
import { FakeHost } from "@/test/host";
import { failure, offline } from "@/test/server";
import { calls, missing, settle, staleText, fakeClock } from "@/test/list";
import { broken, open, soldOut } from "./testing";

fakeClock();

describe("công tắc hết hàng", () => {
  test("đổi ngay, lỗi thì về trạng thái cũ và nói vì sao", async () => {
    const { shop, user } = await open(["barista"]);
    const release = shop.hold("setProductAvailability");
    await user.click(soldOut("Bạc xỉu"));
    expect(soldOut("Bạc xỉu")).toBeChecked();
    shop.fail("setProductAvailability", offline);
    release();
    await screen.findByText("Chưa đổi được Bạc xỉu");
    expect(screen.getByText("Không kết nối được máy chủ. Hãy kiểm tra mạng rồi thử lại.")).toBeInTheDocument();
    expect(soldOut("Bạc xỉu")).not.toBeChecked();
    shop.fail("setProductAvailability", null);
    await user.click(soldOut("Bạc xỉu"));
    await user.click(soldOut("Đen đá"));
    await calls(shop, "setProductAvailability", 3);
    await settle();
    expect(soldOut("Bạc xỉu")).toBeChecked();
    expect(soldOut("Đen đá")).toBeChecked();
  });

  test("bấm nhanh nhiều lần thì gửi lần lượt, và server nhận trạng thái cuối", async () => {
    const { shop, user } = await open(["barista"]);
    const release = shop.hold("setProductAvailability");
    await user.click(soldOut("Bạc xỉu"));
    await user.click(soldOut("Bạc xỉu"));
    await calls(shop, "setProductAvailability", 1);
    release();
    expect((await calls(shop, "setProductAvailability", 2))[1]).toEqual({ sold_out: false });
    await settle();
    expect(soldOut("Bạc xỉu")).not.toBeChecked();
  });

  test("lần tải lại mang dữ liệu cũ không tự bật tắt công tắc vừa bấm", async () => {
    const { shop, user, edit, fill, save } = await open();
    await edit("Đen đá");
    await fill("Mô tả", "Đậm");
    const release = shop.hold("setProductAvailability");
    await user.click(soldOut("Bạc xỉu"));
    await save();
    await screen.findByText("Đã lưu Đen đá");
    await calls(shop, "getMenu", 2);
    await settle();
    expect(soldOut("Bạc xỉu")).toBeChecked();
    release();
  });

  test.each(["tải lại lỗi", "tải lại chậm"])("lưu mục khác thì công tắc vừa bấm vẫn đúng, dù %s", async (how) => {
    for (const kind of ["món", "danh mục", "nhóm"]) {
      const { shop, user, click, saveOther, editCategory, editGroup, fill, save, unmount } = await open();
      await user.click(soldOut("Đen đá"));
      await calls(shop, "setProductAvailability", 1);
      await settle();
      if (how === "tải lại lỗi") shop.fail("getMenu", broken);
      else shop.hold("getMenu");
      if (kind === "món") await saveOther();
      else if (kind === "danh mục") {
        await editCategory("Cà phê");
        await fill("Tên danh mục", "Cà phê máy");
        await save();
        await screen.findByText("Đã lưu Cà phê máy");
      } else {
        await editGroup("Topping");
        await fill("Tên nhóm", "Topping thêm");
        await save();
        await screen.findByText("Đã lưu Topping thêm");
        await click("Món", "tab");
      }
      await settle();
      expect(soldOut("Đen đá")).toBeChecked();
      expect(screen.queryByRole("switch", { name: "Hết hàng: Bạc xỉu" })?.ariaChecked).not.toBe("true");
      unmount();
      FakeHost.current.accounts = [];
    }
  });

  test("bấm bị lỗi thì về trạng thái server đã xác nhận, không phải trạng thái lúc mở màn", async () => {
    const { shop, user, saveOther } = await open();
    await user.click(soldOut("Đen đá"));
    await calls(shop, "setProductAvailability", 1);
    await settle();
    const release = shop.hold("setProductAvailability");
    await user.click(soldOut("Đen đá"));
    shop.fail("getMenu", broken);
    await saveOther();
    shop.fail("setProductAvailability", broken);
    release();
    await screen.findByText("Chưa đổi được Đen đá");
    expect(soldOut("Đen đá")).toBeChecked();
  });

  test("lần bấm sau lỗi thì về trạng thái mà lần đầu đã được xác nhận", async () => {
    const { shop, user, saveOther } = await open();
    const first = shop.hold("setProductAvailability");
    await user.click(soldOut("Đen đá"));
    await user.click(soldOut("Đen đá"));
    await calls(shop, "setProductAvailability", 1);
    const second = shop.hold("setProductAvailability");
    first();
    await calls(shop, "setProductAvailability", 2);
    shop.fail("getMenu", broken);
    await saveOther();
    shop.fail("setProductAvailability", broken);
    second();
    await screen.findByText("Chưa đổi được Đen đá");
    expect(soldOut("Đen đá")).toBeChecked();
  });

  test("danh sách được đọc trước khi server xác nhận công tắc thì không ghi đè công tắc", async () => {
    const { shop, user, saveOther } = await open();
    Object.assign(shop.menu.products[2] ?? {}, { name: "Bản cũ" });
    const release = shop.hold("getMenu");
    await saveOther();
    await calls(shop, "getMenu", 2);
    await user.click(soldOut("Đen đá"));
    await calls(shop, "setProductAvailability", 1);
    await settle();
    release();
    await screen.findByRole("row", { name: "Bản cũ" });
    expect(soldOut("Đen đá")).toBeChecked();
  });

  test("người khác đổi sau đó thì danh sách mới thắng công tắc đã xong", async () => {
    const { shop, user, saveOther } = await open();
    await user.click(soldOut("Đen đá"));
    await calls(shop, "setProductAvailability", 1);
    await settle();
    Object.assign(shop.menu.products[1] ?? {}, { sold_out: false });
    await saveOther();
    await waitFor(() => expect(soldOut("Đen đá")).not.toBeChecked());
  });

  test("món vừa bị ngừng bán: báo lỗi rồi đọc lại, món biến mất", async () => {
    const { shop, user } = await open(["barista"]);
    Object.assign(shop.menu.products[1] ?? {}, { active: false });
    shop.fail("setProductAvailability", () => failure(404, "not_found", "Không tìm thấy"));
    await user.click(soldOut("Đen đá"));
    await screen.findByText("Chưa đổi được Đen đá");
    await waitFor(() => expect(screen.queryByRole("switch", { name: "Hết hàng: Đen đá" })).not.toBeInTheDocument());
  });

  test("mất trả lời mà còn mạng thì đọc lại ngay; vẫn lỗi thì hẹn lại, không dồn", async () => {
    const { shop, user } = await open();
    shop.loseAnswer("setProductAvailability", offline);
    await user.click(soldOut("Đen đá"));
    await screen.findByText("Chưa đổi được Đen đá");
    await waitFor(() => expect(soldOut("Đen đá")).toBeChecked());
    missing(staleText);
    await calls(shop, "getMenu", 2);

    shop.loseAnswer("setProductAvailability", offline);
    shop.fail("getMenu", offline);
    await user.click(soldOut("Đen đá"));
    await screen.findByText(staleText);
    await calls(shop, "getMenu", 3);
    await act(() => vi.advanceTimersByTimeAsync(5000));
    await calls(shop, "getMenu", 4);
    await settle();
    // Lần sau chỉ được hẹn khi lần này xong.
    shop.fail("getMenu", null);
    const release = shop.hold("getMenu");
    await act(() => vi.advanceTimersByTimeAsync(5000));
    await calls(shop, "getMenu", 5);
    await act(() => vi.advanceTimersByTimeAsync(15_000));
    await calls(shop, "getMenu", 5);
    release();
    await waitFor(() => expect(soldOut("Đen đá")).not.toBeChecked());
    missing(staleText);
    await act(() => vi.advanceTimersByTimeAsync(15_000));
    await calls(shop, "getMenu", 5);
  });

  test("đang mất mạng thì chờ có mạng lại rồi tải ngay", async () => {
    const { shop, host, user } = await open();
    act(() => void host.set({ online: false }));
    shop.loseAnswer("setProductAvailability", offline);
    await user.click(soldOut("Đen đá"));
    await screen.findByText(staleText);
    await act(() => vi.advanceTimersByTimeAsync(15_000));
    await calls(shop, "getMenu", 1);
    act(() => void host.set({ online: true }));
    await waitFor(() => expect(soldOut("Đen đá")).toBeChecked());
    missing(staleText);
  });
});
