import { ClockIcon } from "@phosphor-icons/react/dist/csr/Clock";
import { act, screen, waitFor } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import type { Screen } from "@/platform/screen";
import { startSession } from "@/platform/session";
import { FakeHost, staff } from "@/test/host";
import { fakeClock, reconnect, settle, wait } from "@/test/list";
import { renderApp } from "@/test/render";
import { failure } from "@/test/server";
import { openShift } from "@/test/shop-orders";
import sales from "./screen";
import { button, cashier, collect, line, lines, open, reason, sampleShop, tile, total } from "./testing";

fakeClock();

const why = (text: string) => waitFor(() => expect(reason()).toBe(text));

const shiftScreen: Screen = {
  id: "shift",
  title: "Ca và két tiền",
  permission: "shifts.operate",
  order: 30,
  icon: ClockIcon,
  component: () => <h1>Màn ca</h1>,
};

describe("ca làm việc", () => {
  test("chưa mở ca thì khóa; chưa có màn Ca thì không có nút đến đó", async () => {
    const shop = sampleShop();
    shop.shift = null;
    const { add } = await open({ shop });
    await add();
    await why("Chưa mở ca");
    expect(collect()).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Đến màn Ca" })).not.toBeInTheDocument();
    // Mở ca ở máy khác.
    shop.shift = openShift();
    reconnect();
    await waitFor(() => expect(collect()).toBeEnabled());
  });

  test("có màn Ca thì nút đưa đến đó", async () => {
    const shop = sampleShop();
    shop.shift = null;
    shop.install();
    const lan = staff("lan", cashier, "Lan");
    FakeHost.current.accounts.push(lan);
    FakeHost.current.signIn(lan);
    const { user } = await renderApp([sales, shiftScreen]);
    await user.click(await screen.findByRole("button", { name: /^Trà đá/ }));
    await user.click(await screen.findByRole("button", { name: "Đến màn Ca" }));
    expect(await screen.findByRole("heading", { name: "Màn ca" })).toBeInTheDocument();
  });

  test("ca đang đếm két thì nói đã ngừng bán", async () => {
    const shop = sampleShop();
    shop.shift = openShift("COUNTING");
    const { add } = await open({ shop });
    await add();
    await waitFor(() => expect(reason()).toBe("Ca đang đếm két nên đã ngừng bán"));
  });

  test("không có quyền xem ca, hoặc đọc ca bị lỗi, thì để server quyết định", async () => {
    const shop = sampleShop(["menu.read", "orders.sell"]);
    const { add } = await open({ shop });
    await add();
    await waitFor(() => expect(collect()).toBeEnabled());
    expect(shop.of("getCurrentShift")).toHaveLength(0);
  });
});

test("không được xem menu thì nói vậy, và không gọi menu", async () => {
  const shop = sampleShop(["orders.sell"]);
  await open({ shop, wait: false });
  expect(await screen.findByText("Tài khoản này không được xem menu nên không thêm món được")).toBeInTheDocument();
  expect(shop.of("getMenu")).toHaveLength(0);
});

describe("menu", () => {
  test("tải lỗi thì có thử lại; đã có menu thì giữ và báo có thể cũ", async () => {
    const shop = sampleShop();
    shop.fail("getMenu", () => failure(500, "internal", "Máy chủ đang gặp sự cố."));
    const { click } = await open({ shop, wait: false });
    expect(await screen.findByText("Máy chủ đang gặp sự cố.")).toBeInTheDocument();
    shop.fail("getMenu", null);
    await click("Thử lại");
    expect(await screen.findByRole("button", { name: /^Latte/ })).toBeInTheDocument();
    shop.fail("getMenu", () => failure(500, "internal", "Máy chủ đang gặp sự cố."));
    reconnect();
    expect(await screen.findByText(/Thông tin có thể đã cũ/)).toBeInTheDocument();
    expect(tile("Latte")).toBeEnabled();
  });

  test("chưa có món nào", async () => {
    const shop = sampleShop();
    shop.menu.products = [];
    await open({ shop, wait: false });
    expect(await screen.findByText("Menu chưa có món nào")).toBeInTheDocument();
  });
});

test("mất mạng vẫn sửa được đơn; có mạng lại thì tự báo giá", async () => {
  const { shop, host, add } = await open();
  shop.fail("quoteOrder", () => failure(504, "offline", "Không kết nối được máy chủ."));
  act(() => void host.set({ online: false }));
  await add();
  await add("Trà đá");
  expect(lines()).toHaveLength(2);
  await why("Mất kết nối máy chủ");
  expect(collect()).toBeDisabled();
  await settle();
  const before = shop.of("quoteOrder").length;
  await wait();
  expect(shop.of("quoteOrder")).toHaveLength(before);
  shop.fail("quoteOrder", null);
  act(() => void host.set({ online: true }));
  await waitFor(() => expect(total()).toBe("34.000đ"));
  expect(collect()).toBeEnabled();
});

/** Mở app khi file giỏ hàng đã có nội dung `patch` trong giỏ của lan. */
async function openWith(patch: object, file: object = {}) {
  const name = (await openedFile()) ?? "";
  const pending = {
    key: "k",
    operation: "createOrder",
    order_id: null,
    body: JSON.stringify({ lines: [], expected_total: 5000 }),
    at: new Date().toISOString(),
  };
  const item = {
    id: "d1",
    product_id: "Trà đá",
    product_name: "Trà đá",
    variant_id: "Trà đá M",
    variant_name: "M",
    modifiers: [],
    quantity: 1,
    note: "",
  };
  const cart = { lines: [item], note: "", order: null, pending: null, refused: [], ...patch };
  if ("pending" in patch) cart.pending = pending as never;
  FakeHost.current.files.set(
    name,
    JSON.stringify({ version: 1, carts: { "id-lan": cart }, held: [], damaged: false, ...file }),
  );
  return open();
}

/** Tên file giỏ của máy chủ đang dùng. */
async function openedFile() {
  await startSession();
  const { fileName } = await import("./cart/file");
  return fileName(FakeHost.current.state.server_url);
}

describe("trạng thái của giỏ", () => {
  test("chưa rõ kết quả: giỏ khóa và nói rõ, không nói là thất bại", async () => {
    const { add } = await openWith({ pending: true });
    await why("Chưa rõ đã thu tiền hay chưa");
    expect(collect()).toBeDisabled();
    expect(screen.getByText(/Không sửa được đơn này/)).toBeInTheDocument();
    expect(line().getByRole("button", { name: "Thêm một Trà đá" })).toBeDisabled();
    expect(button("Lưu chờ")).toBeDisabled();
    expect(button("Xóa đơn")).toBeDisabled();
    await add();
    expect(await screen.findByText(/Chưa rõ kết quả của lần gửi trước/)).toBeInTheDocument();
    expect(lines()).toHaveLength(1);
  });

  test("đơn đang chờ thanh toán: nói số đơn và khóa giỏ, kể cả món phải chọn size", async () => {
    const { add } = await openWith({ order: { id: "o1", number: "042" } });
    await why("Đơn 042 đang chờ thanh toán");
    await add("Latte");
    expect(await screen.findByText(/Giỏ này đã có đơn chờ thanh toán/)).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Latte" })).not.toBeInTheDocument();
  });

  test("file giỏ hỏng: nhắc tra cứu đơn, khóa thu tiền đến khi thu ngân xác nhận", async () => {
    const { add, click } = await openWith({}, { damaged: true });
    await add();
    expect(screen.getByText(/Tra cứu các đơn gần đây/)).toBeInTheDocument();
    await why("Đọc lời báo ở trên trước khi thu tiền");
    await click("Đã kiểm tra");
    await waitFor(() => expect(collect()).toBeEnabled());
    expect(screen.queryByText(/Tra cứu các đơn gần đây/)).not.toBeInTheDocument();
  });

  test("không đọc được giỏ thì có nút thử lại", async () => {
    FakeHost.current.override["Files.Load"] = () => {
      throw new Error("ổ đĩa lỗi");
    };
    const { add, click } = await open();
    expect(await screen.findByText("Không đọc được giỏ hàng trên máy này.")).toBeInTheDocument();
    await why("Chưa đọc được giỏ hàng");
    await add();
    expect(await screen.findByText(/Hãy thử lại\.$/)).toBeInTheDocument();
    delete FakeHost.current.override["Files.Load"];
    await click("Đọc lại");
    expect(await screen.findByText("Bấm món để thêm vào đơn")).toBeInTheDocument();
  });

  test("không ghi được giỏ thì báo, hỏi khi đóng cửa sổ, và ghi lại được", async () => {
    const { host, add, click } = await open();
    host.override["Files.Save"] = () => {
      throw new Error("ổ đĩa đầy");
    };
    await add();
    expect(await screen.findByText(/Chưa ghi được đơn này xuống máy/)).toBeInTheDocument();
    await waitFor(() => expect(host.unsaved).toBe(true));
    delete host.override["Files.Save"];
    await click("Ghi lại");
    await waitFor(() => expect(host.unsaved).toBe(false));
    expect(screen.queryByText(/Chưa ghi được đơn này/)).not.toBeInTheDocument();
  });
});
