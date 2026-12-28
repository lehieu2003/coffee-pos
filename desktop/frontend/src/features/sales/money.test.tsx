import { act, screen, waitFor } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import { calls, fakeClock, reconnect, settle, wait } from "@/test/list";
import { failure } from "@/test/server";
import { button, collect, line, open, reason, rest, sampleShop, total } from "./testing";

fakeClock();

const shown = (text: string) => waitFor(() => expect(total()).toBe(text));

describe("tổng tiền", () => {
  test("lấy từ báo giá; giỏ vừa đổi thì tổng cũ biến mất và nút thu tiền khóa đến khi có báo giá mới", async () => {
    const { shop, add } = await open();
    await add();
    await shown("29.000đ");
    expect(collect()).toBeEnabled();
    const release = shop.hold("quoteOrder");
    await add("Trà đá");
    expect(total()).toBe("");
    expect(collect()).toBeDisabled();
    expect(reason()).toBe("Đang tính tiền");
    // Dòng chưa đổi vẫn giữ tiền của nó.
    expect(line(0).getByText("29.000đ")).toBeInTheDocument();
    release();
    await shown("34.000đ");
    expect(reason()).toBe("");
  });

  test("báo giá cũ về muộn bị bỏ", async () => {
    const { shop, add } = await open();
    const release = shop.hold("quoteOrder");
    await add();
    await calls(shop, "quoteOrder", 1);
    const later = shop.hold("quoteOrder");
    await add();
    await calls(shop, "quoteOrder", 2);
    release();
    await settle();
    expect(total()).toBe("");
    later();
    await shown("58.000đ");
  });

  test("giá đổi khi đơn đang mở: tổng mới, và dòng nói giá cũ để báo lại khách", async () => {
    const { shop, add } = await open();
    await add();
    await add("Trà đá");
    await shown("34.000đ");
    Object.assign(shop.menu.products[0]?.variants[0] ?? {}, { price: 32_000 });
    reconnect();
    await shown("37.000đ");
    expect(line(0).getByText("Giá vừa đổi, trước là 29.000đ")).toBeInTheDocument();
    expect(line(1).queryByText(/Giá vừa đổi/)).not.toBeInTheDocument();
  });

  test("món hết hàng mà menu chưa kịp biết: lỗi của server nằm ở đúng dòng, đơn giữ nguyên", async () => {
    const shop = sampleShop();
    const { add } = await open({ shop });
    await add();
    await shown("29.000đ");
    shop.fail("quoteOrder", () => failure(409, "item_unavailable", "Trà đá đã hết hàng", "lines[1]"));
    await add("Trà đá");
    expect(await line(1).findByText("Trà đá đã hết hàng")).toBeInTheDocument();
    expect(line(0).queryByText(/hết hàng/)).not.toBeInTheDocument();
    expect(reason()).toBe("Có món không bán được");
    expect(collect()).toBeDisabled();
  });

  test("server lỗi thì nói chưa tính được, có nút thử lại, và tự thử lại", async () => {
    const { shop, user, add } = await open();
    shop.fail("quoteOrder", () => failure(500, "internal", "Máy chủ đang gặp sự cố."));
    await add();
    await waitFor(() => expect(reason()).toContain("Chưa tính được tiền"));
    await user.click(button("Tính lại"));
    await calls(shop, "quoteOrder", 2);
    shop.fail("quoteOrder", null);
    await wait();
    await shown("29.000đ");
  });
});

describe("thu tiền", () => {
  test("F9 hoặc nút mở phần thu tiền với đúng báo giá đang thấy; xong thì về đơn và báo giá lại", async () => {
    const { shop, user, add, click } = await open();
    await user.keyboard("{F9}");
    expect(screen.queryByRole("heading", { name: /^Thu/ })).not.toBeInTheDocument();
    await add();
    await shown("29.000đ");
    await user.keyboard("{F9}");
    expect(screen.getByRole("heading", { name: "Thu 29000" })).toBeInTheDocument();
    await click("Xong");
    await calls(shop, "quoteOrder", 2);
    await shown("29.000đ");
    await user.click(collect());
    expect(screen.getByRole("heading", { name: "Thu 29000" })).toBeInTheDocument();
  });

  test("F9 không chạy khi hộp thoại hay khung chọn món đang mở, hoặc khi phím đang giữ", async () => {
    const { user, add, click } = await open();
    await add();
    await shown("29.000đ");
    const closed = async () => {
      await user.keyboard("{F9}");
      expect(screen.queryByRole("heading", { name: /^Thu/ })).not.toBeInTheDocument();
    };
    await add("Latte");
    await closed();
    await click("Đóng");
    await rest();
    await click("Lưu chờ");
    await closed();
    await click("Hủy");
    await act(async () => {
      document.dispatchEvent(new KeyboardEvent("keydown", { key: "F9", repeat: true, bubbles: true }));
    });
    expect(screen.queryByRole("heading", { name: /^Thu/ })).not.toBeInTheDocument();
  });

  test("F9 không vượt qua lý do đang khóa nút", async () => {
    const shop = sampleShop();
    shop.shift = null;
    const { user, add } = await open({ shop });
    await add();
    await shown("29.000đ");
    expect(reason()).toBe("Chưa mở ca");
    await user.keyboard("{F9}");
    expect(screen.queryByRole("heading", { name: /^Thu/ })).not.toBeInTheDocument();
  });

  test("báo giá lại vì menu đổi: nút khóa đến khi có tổng mới, dù đơn không đổi", async () => {
    const { shop, add } = await open();
    await add();
    await shown("29.000đ");
    const release = shop.hold("quoteOrder");
    reconnect();
    await waitFor(() => expect(reason()).toBe("Đang tính tiền"));
    expect(collect()).toBeDisabled();
    release();
    await waitFor(() => expect(collect()).toBeEnabled());
  });

  test("chưa biết tình trạng ca thì nút khóa", async () => {
    const shop = sampleShop();
    const release = shop.hold("getCurrentShift");
    const { add } = await open({ shop });
    await add();
    await shown("29.000đ");
    expect(reason()).toBe("Đang kiểm tra ca");
    expect(collect()).toBeDisabled();
    release();
    await waitFor(() => expect(collect()).toBeEnabled());
  });

  test("bản app chưa có phần thu tiền thì nút khóa và nói vậy", async () => {
    const { add } = await open({ checkout: false });
    await add();
    await shown("29.000đ");
    expect(collect()).toBeDisabled();
    expect(reason()).toBe("Bản app này chưa thu tiền được");
  });
});
