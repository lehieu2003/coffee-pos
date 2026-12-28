import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import { reconnect } from "@/test/list";
import { button, line, lines, open, rest, sampleShop, search, tile } from "./testing";

describe("chọn món", () => {
  test("món một size bấm một lần là vào đơn; bấm nữa thì thêm số lượng", async () => {
    const { add } = await open();
    expect(tile("Cà phê sữa đá")).toHaveTextContent("29.000đ");
    expect(tile("Cà phê sữa đá")).toHaveTextContent("CPSD");
    await add();
    await add();
    expect(lines()).toHaveLength(1);
    expect(line().getByText("Cà phê sữa đá")).toBeInTheDocument();
    expect(line().getByText("2")).toBeInTheDocument();
    expect(tile("Cà phê sữa đá")).toHaveAccessibleName(/2 trong đơn/);
  });

  test("món nhiều size mở khung chọn; chưa chọn size thì nói rõ và không thêm", async () => {
    const { user, add, click } = await open();
    await add("Latte");
    expect(lines()).toHaveLength(0);
    expect(screen.getByRole("heading", { name: "Latte" })).toBeInTheDocument();
    expect(button(/^M 45.000đ/)).toHaveFocus();
    await click("Thêm vào đơn");
    expect(screen.getByRole("alert")).toHaveTextContent("Còn thiếu: Size");
    expect(button(/^M 45.000đ/)).toHaveFocus();
    await click(/^L 55.000đ/);
    await click("Tăng số lượng");
    await user.type(screen.getByRole("textbox", { name: "Ghi chú" }), "nóng");
    await click("Thêm vào đơn");
    expect(line().getByText("Latte L")).toBeInTheDocument();
    expect(line().getByText("nóng")).toBeInTheDocument();
    expect(line().getByText("2")).toBeInTheDocument();
    expect(tile("Latte")).toHaveFocus();
  });

  test("chưa đủ nhóm bắt buộc thì nói còn thiếu nhóm nào", async () => {
    const { add, click } = await open();
    await add("Trà đào");
    await click("Thêm vào đơn");
    expect(screen.getByRole("alert")).toHaveTextContent("Còn thiếu: Đường");
    await click("50% đường");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await click(/^Thạch/);
    await click("Thêm vào đơn");
    expect(line().getByText("50% đường, Thạch")).toBeInTheDocument();
  });

  test("tùy chọn hết hàng và nhóm đã đủ thì không bấm được", async () => {
    const shop = sampleShop();
    Object.assign(shop.menu.modifier_groups[0]?.modifiers[1] ?? {}, { sold_out: true });
    const { add, click } = await open({ shop });
    await add("Trà đào");
    expect(button(/^100% đường.*Hết hàng/)).toBeDisabled();
    await click(/^Thạch/);
    await click(/^Trân châu/);
    expect(button(/^Kem cheese/)).toBeDisabled();
    await click(/^Thạch/);
    expect(button(/^Kem cheese/)).toBeEnabled();
  });

  test("món hết hàng vẫn thấy, có chữ, và không bấm được", async () => {
    await open();
    expect(tile("Bạc xỉu")).toBeDisabled();
    expect(within(tile("Bạc xỉu")).getByText("Hết hàng")).toBeInTheDocument();
  });

  test("số lượng gõ sai thì báo ngay dưới ô và không thêm", async () => {
    const { user, add, click } = await open();
    await add("Trà đào");
    await click("50% đường");
    const quantity = screen.getByRole("textbox", { name: "Số lượng" });
    await user.clear(quantity);
    await user.type(quantity, "120");
    await click("Thêm vào đơn");
    expect(screen.getByText("Nhập số từ 1 đến 99")).toBeInTheDocument();
    expect(quantity).toHaveFocus();
    await user.clear(quantity);
    await user.type(quantity, "12{Enter}");
    expect(line().getByText("12")).toBeInTheDocument();
  });

  test("đang chọn mà món hết hàng thì báo ngay và không thêm được", async () => {
    const { shop, add, click } = await open();
    await add("Latte");
    await click(/^M 45.000đ/);
    Object.assign(shop.menu.products[1] ?? {}, { sold_out: true });
    reconnect();
    expect(await screen.findByText("Latte vừa hết hàng")).toBeInTheDocument();
    await click("Thêm vào đơn");
    expect(lines()).toHaveLength(0);
  });
});

describe("tìm món", () => {
  test("gõ mã tắt rồi Enter là vào đơn, và ô tìm trống lại cho món kế", async () => {
    const { user } = await open();
    await user.keyboard("/");
    expect(search()).toHaveFocus();
    expect(search()).toHaveValue("");
    await user.keyboard("cpsd");
    expect(screen.queryByRole("button", { name: /^Latte/ })).not.toBeInTheDocument();
    await user.keyboard("{Enter}");
    expect(line().getByText("Cà phê sữa đá")).toBeInTheDocument();
    expect(search()).toHaveValue("");
    expect(search()).toHaveFocus();
  });

  test("hai món trùng mã thì Enter không đoán; món hết hàng thì Enter không thêm", async () => {
    const { user } = await open();
    await user.type(search(), "td{Enter}");
    expect(tile("Trà đào")).toBeInTheDocument();
    expect(tile("Trà đá")).toBeInTheDocument();
    await user.clear(search());
    await user.type(search(), "bx{Enter}");
    expect(lines()).toHaveLength(0);
  });

  test("chọn danh mục thì chỉ còn món của nó và bỏ chữ đang tìm; tìm thì tìm cả menu", async () => {
    const { user, click } = await open();
    await user.type(search(), "latte");
    await click("Trà");
    expect(search()).toHaveValue("");
    expect(button("Trà")).toHaveAttribute("aria-pressed", "true");
    expect(screen.queryByRole("button", { name: /^Latte/ })).not.toBeInTheDocument();
    await user.type(search(), "latte");
    expect(tile("Latte")).toBeInTheDocument();
    expect(button("Tất cả")).toHaveAttribute("aria-pressed", "true");
  });

  test("bộ gõ Telex đổi dd thành đ thì mã tắt vẫn đúng, và Enter vẫn thêm món", async () => {
    const shop = sampleShop();
    shop.menu.product("Cà phê đen đá", "Cà phê", { M: 25_000 });
    const { user } = await open({ shop });
    await user.type(search(), "cpđ{Enter}");
    expect(line().getByText("Cà phê đen đá")).toBeInTheDocument();
  });

  test("phím / chọn sẵn chữ cũ, để gõ món kế không bị nối vào", async () => {
    const { user, add } = await open();
    await user.type(search(), "trà đá");
    await add("Trà đá");
    await user.keyboard("/latte");
    expect(search()).toHaveValue("latte");
  });

  test("cả lưới món là một điểm dừng Tab; mũi tên đi giữa các món, bỏ qua món hết hàng", async () => {
    const { user } = await open();
    tile("Cà phê sữa đá").focus();
    await user.keyboard("{ArrowRight}");
    expect(tile("Latte")).toHaveFocus();
    await user.keyboard("{ArrowRight}");
    expect(tile("Trà đào")).toHaveFocus();
    await user.keyboard("{End}");
    expect(tile("Trà đá")).toHaveFocus();
    await user.keyboard("{Home}{ArrowRight}");
    expect(tile("Latte")).toHaveFocus();
    await user.tab({ shift: true });
    expect(button("Trà")).toHaveFocus();
    await user.tab();
    expect(tile("Latte")).toHaveFocus();
    await user.tab();
    expect(screen.getByRole("group", { name: "Món" })).not.toContainElement(document.activeElement as HTMLElement);
  });

  test("không tìm thấy thì có nút xem lại mọi món", async () => {
    const { user, click } = await open();
    await user.type(search(), "zzz");
    expect(screen.getByText("Không tìm thấy món nào")).toBeInTheDocument();
    await click("Xem tất cả món");
    expect(tile("Latte")).toBeInTheDocument();
    expect(search()).toHaveFocus();
  });

  test("phím / trong ô nhập là chữ, và không chạy khi hộp thoại đang mở", async () => {
    const { user, add, click } = await open();
    await add("Latte");
    const note = screen.getByRole("textbox", { name: "Ghi chú" });
    await user.type(note, "1/2 đá");
    expect(note).toHaveValue("1/2 đá");
    await click("Đóng");
    await add();
    await rest();
    await click("Lưu chờ");
    await click("Hủy");
    await click("Lưu chờ");
    button("Hủy").focus();
    await user.keyboard("/");
    await waitFor(() => expect(screen.getByRole("dialog")).toContainElement(document.activeElement as HTMLElement));
  });
});
