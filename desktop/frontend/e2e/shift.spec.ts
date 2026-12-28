import { randomUUID } from "node:crypto";
import { type Browser, expect, type Page, test } from "@playwright/test";
import type { components } from "../src/generated/api";
import { doubleText, inspect, reachByWheel, signedIn, signIn, sizes, tokenOf } from "./app";
import { ownServer, type Server, shared } from "./server";
import { startWebhost } from "./webhost";

type Schemas = components["schemas"];

const button = (page: Page, name: string) => page.getByRole("button", { name, exact: true });
const box = (page: Page, name: string) => page.getByRole("textbox", { name, exact: true });
const counts = (page: Page) => page.getByRole("list", { name: "Các lần đếm" }).getByRole("listitem");
const confirm = (page: Page, name: string) => page.getByRole("alertdialog").getByRole("button", { name }).click();

/** Kiểm tra bố cục và trợ năng; lưu ảnh khi có thư mục E2E_SCREENSHOTS. */
const look = (page: Page, name: string) => {
  const directory = process.env.E2E_SCREENSHOTS;
  return inspect(page, directory && `${directory}/${test.info().project.name}-ca-${name}`);
};

/** Chạy với một server riêng, vì mỗi quán chỉ có một ca. */
async function withShop(browser: Browser, work: (server: Server, open: () => Promise<Page>) => Promise<void>) {
  const server = await ownServer();
  const webhost = await startWebhost(process.env[shared.webhost] ?? "", server.url);
  const open = async () => {
    const context = await browser.newContext({ baseURL: webhost.url });
    const page = await context.newPage();
    await page.goto("/");
    return page;
  };
  try {
    await work(server, open);
  } catch (error) {
    await test.info().attach("log của server", { body: await server.logs().catch(String) });
    throw error;
  } finally {
    await Promise.all(browser.contexts().map((context) => context.close()));
    await webhost.stop();
    await server.remove();
  }
}

/** Gọi API với quyền của người đang mở app. */
async function caller(page: Page, server: Server) {
  const token = await tokenOf(page);
  return async <T>(path: string, body: unknown): Promise<T> => {
    const response = await fetch(server.url + path, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
        "Idempotency-Key": randomUUID(),
      },
      body: JSON.stringify(body),
    });
    expect(response.ok, `${path}: ${await response.clone().text()}`).toBe(true);
    return (await response.json()) as T;
  };
}

/** Tạo món giá 60.000đ và trả về hàm bán nó; không có `payment` thì đơn chờ thanh toán. */
async function seller(page: Page, server: Server) {
  const post = await caller(page, server);
  const category = await post<Schemas["Category"]>("/v1/categories", { name: "Cà phê", position: 0, active: true });
  const product = await post<Schemas["Product"]>("/v1/products", {
    name: "Bạc xỉu",
    category_id: category.id,
    description: "",
    position: 0,
    active: true,
    modifier_group_ids: [],
    variants: [{ name: "M", price: 60_000, position: 0, active: true }],
  });
  const lines = [{ variant_id: product.variants[0]?.id, modifier_ids: [], quantity: 1, note: "" }];
  return (payment?: Schemas["PaymentInput"]) =>
    post<Schemas["Order"]>("/v1/orders", { lines, expected_total: 60_000, payment });
}

async function move(page: Page, kind: "thu" | "chi", amount: string, reason: string): Promise<void> {
  await button(page, kind === "thu" ? "Thu khác" : "Chi khác").click();
  await box(page, "Số tiền").fill(amount);
  await box(page, "Lý do").fill(reason);
  await button(page, `Ghi khoản ${kind}`).click();
  await expect(page.getByRole("list", { name: "Thu, chi khác" })).toContainText(reason);
}

test("một ca từ lúc mở đến lúc chốt, mất trả lời khi chốt rồi mở lại app", async ({ browser }) => {
  test.setTimeout(240_000);
  await withShop(browser, async (server, open) => {
    await server.createManager("chuquan", "Chủ Quán");
    const owner = await open();
    await signIn(owner, "chuquan");
    await signedIn(owner);
    const post = await caller(owner, server);
    await post("/v1/staff", {
      username: "lan",
      display_name: "Lan",
      password: "mat-khau-dai",
      roles: ["cashier"],
    });
    const sell = await seller(owner, server);
    const page = await open();
    await signIn(page, "lan");
    await signedIn(page);

    await test.step("mở ca, đi từ màn bán hàng đang có món", async () => {
      await page.getByRole("button", { name: /^Bạc xỉu/ }).click();
      await expect(page.getByRole("status", { name: "Lý do chưa thu được tiền" })).toHaveText("Chưa mở ca");
      await button(page, "Đến màn Ca").click();
      await expect(page.getByText("Chưa mở ca")).toBeVisible();
      await look(page, "chua-mo");
      await box(page, "Tiền đầu ca").fill("500.000");
      await button(page, "Mở ca").click();
      await expect(page.getByText("Đang bán")).toBeVisible();
      // Màn của quản lý tự theo kịp.
      await button(owner, "Ca và két tiền").click();
      await expect(owner.getByText("Đang bán")).toBeVisible();
      // Quay lại bán: đơn còn nguyên và không còn bị khóa vì chưa mở ca.
      await button(page, "Bán hàng").click();
      await expect(page.getByRole("status", { name: "Tổng tiền" })).toHaveText("60.000đ");
      await expect(button(page, "Đến màn Ca")).toHaveCount(0);
      await expect(page.getByRole("status", { name: "Lý do chưa thu được tiền" })).not.toHaveText("Chưa mở ca");
      await button(page, "Ca và két tiền").click();
    });

    await test.step("thu, chi khác", async () => {
      await sell({ method: "cash", tendered: 60_000 });
      await move(page, "thu", "50.000", "Tiền lẻ");
      await move(page, "chi", "30k", "Mua đá");
      await look(page, "dang-ban");
      await button(page, "Chi khác").click();
      await look(page, "chi-khac");
      await button(page, "Đóng").click();
    });

    // Đáng có: 500.000 + 60.000 + 50.000 - 30.000 = 580.000.
    await test.step("còn đơn chờ thì chưa đếm được, và chưa ai biết số đáng có", async () => {
      const waiting = await sell();
      await button(page, "Đếm két").click();
      await expect(page.getByRole("list", { name: "Đơn chờ thanh toán" })).toContainText(`Đơn ${waiting.number}`);
      await expect(button(page, "Ghi lần đếm")).toBeDisabled();
      await look(page, "don-cho");
      await post(`/v1/orders/${waiting.id}/cancel`, { reason: "Khách về" });
      await expect(button(page, "Ghi lần đếm")).toBeEnabled();
      await expect(page.getByText("Bắt đầu đếm là ngừng bán", { exact: false })).toBeVisible();
      await expect(page.locator("body")).not.toContainText("580.000");
    });

    await test.step("tắt app khi đang đếm thì mở lại đúng chỗ", async () => {
      await box(page, "500.000đ").fill("1");
      await box(page, "20.000đ").fill("3");
      await expect(page.getByRole("status", { name: "Tổng đếm được" })).toHaveText("560.000đ");
      await look(page, "dem-ket");
      await page.request.post("/webhost/restart");
      await page.reload();
      await signedIn(page);
      await button(page, "Ca và két tiền").click();
      await expect(box(page, "20.000đ")).toHaveValue("3");
      await expect(page.getByRole("status", { name: "Tổng đếm được" })).toHaveText("560.000đ");
    });

    await test.step("đếm lệch, rồi đếm lại", async () => {
      await button(page, "Ghi lần đếm").click();
      await look(page, "hoi-ngung-ban");
      await confirm(page, "Ngừng bán và ghi");
      await expect(counts(page)).toHaveCount(1);
      await expect(counts(page).first()).toContainText("Thiếu 20.000đ");
      await look(page, "ket-qua");
      await button(page, "Đếm lại").click();
      await page.getByRole("tab", { name: "Nhập tổng" }).click();
      await box(page, "Tổng tiền trong két").fill("585.000");
      await button(page, "Ghi lần đếm").click();
      await confirm(page, "Ghi lần đếm");
      await expect(counts(page)).toHaveCount(2);
      await expect(counts(page).first()).toContainText("Thiếu 20.000đ");
      await expect(counts(page).last()).toContainText("Thừa 5.000đ");
    });

    await test.step("server đòi ghi chú", async () => {
      await button(page, "Chốt ca").click();
      await confirm(page, "Chốt ca");
      await expect(box(page, "Ghi chú")).toBeFocused();
      await expect(box(page, "Ghi chú")).toHaveAccessibleDescription(/ghi chú/i);
      await look(page, "thieu-ghi-chu");
      await box(page, "Ghi chú").fill("Khách không lấy tiền thừa");
    });

    await test.step("mất trả lời khi chốt, mở lại app rồi gửi lại", async () => {
      const keys: (string | undefined)[] = [];
      await page.route("**/v1/shifts/*/close*", async (route) => {
        keys.push(route.request().headers()["idempotency-key"]);
        // Server ghi xong, nhưng trả lời không về đến app.
        if (keys.length === 1) await route.fetch();
        return keys.length === 1 ? route.abort() : route.continue();
      });
      await button(page, "Chốt ca").click();
      await confirm(page, "Chốt ca");
      await expect(page.getByText("Chưa rõ đã chốt ca hay chưa.")).toBeVisible();
      await expect.poll(() => server.sql("SELECT count(*) FROM shifts WHERE status = 'CLOSED'")).toBe("1");
      await page.request.post("/webhost/restart");
      await page.reload();
      await signedIn(page);
      await button(page, "Ca và két tiền").click();
      await expect(page.getByText("Chưa rõ đã chốt ca hay chưa.")).toBeVisible();
      await look(page, "chua-ro");
      await button(page, "Gửi lại").click();
      await expect(page.getByRole("heading", { name: "Đã chốt ca" })).toBeVisible();
      await expect(counts(page)).toHaveCount(2);
      await look(page, "da-chot");
      expect(keys).toHaveLength(2);
      expect(keys[0]).toMatch(/^[0-9a-f-]{36}$/);
      expect(keys[1]).toBe(keys[0]);
      await button(page, "Xong").click();
      await expect(page.getByText("Chưa mở ca")).toBeVisible();
    });

    await test.step("quản lý xem lịch sử ca", async () => {
      await owner.getByRole("tab", { name: "Lịch sử ca" }).click();
      const row = owner.getByRole("row", { name: /^Ca / });
      await expect(row).toContainText("Thừa 5.000đ");
      await row.click();
      await expect(counts(owner)).toHaveCount(2);
      await expect(counts(owner).first()).toContainText("Thiếu 20.000đ");
      await look(owner, "lich-su");
    });
  });
});

test("số lớn, lý do dài và chữ gấp đôi: không tràn, nút nào cũng tới được", async ({ browser }) => {
  test.setTimeout(240_000);
  await withShop(browser, async (server, open) => {
    await server.createManager("chuquan", "Ươ".repeat(50));
    const page = await open();
    await signIn(page, "chuquan");
    await signedIn(page);
    await button(page, "Ca và két tiền").click();
    await box(page, "Tiền đầu ca").fill("100.000.000");
    await button(page, "Mở ca").click();
    await move(page, "chi", "100.000.000", "Ươ".repeat(50));
    await look(page, "dai-dang-ban");
    await button(page, "Đếm két").click();
    await box(page, "500.000đ").fill("9999");
    await look(page, "dai-dem-ket");
    for (const size of sizes) {
      // oxlint-disable-next-line no-await-in-loop
      await page.setViewportSize(size);
      // oxlint-disable-next-line no-await-in-loop
      await expect(button(page, "Ghi lần đếm")).toBeInViewport({ ratio: 1 });
    }
    await button(page, "Ghi lần đếm").click();
    await confirm(page, "Ngừng bán và ghi");
    await box(page, "Ghi chú").fill("Ươ".repeat(250));
    await look(page, "dai-ket-qua");

    await doubleText(page);
    await page.setViewportSize({ width: 512, height: 360 });
    const main = page.getByRole("main");
    await reachByWheel(page, main);
    await button(page, "Đếm lại").click();
    await reachByWheel(page, main);
    await button(page, "Quay lại").click();
    await page.getByRole("tab", { name: "Lịch sử ca" }).click();
    await expect(page.getByRole("row", { name: /^Ca / })).toBeVisible();
    // Cuộn từ đầu trang; đưa focus vào hàng trước thì trang đã cuộn xuống sẵn.
    await reachByWheel(page, main);
    await page.getByRole("row", { name: /^Ca / }).focus();
    await page.keyboard.press("Enter");
    await expect(counts(page)).toHaveCount(1);
    await reachByWheel(page, main);
  });
});
