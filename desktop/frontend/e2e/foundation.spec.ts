import { join } from "node:path";
import { type Browser, expect, type Page, test } from "@playwright/test";
import { checkAudit, checkLogs, refuseBarista, snapshot } from "./audit";
import { inspect, signIn, signedIn, tokenOf } from "./app";
import { ownServer, type Server, shared } from "./server";
import { startWebhost } from "./webhost";

// Mật khẩu của các tài khoản thử. Không cái nào được xuất hiện trong log hay nhật ký.
const owners = "mat-khau-chu-quan";
const baristas = "mat-khau-pha-che";
const deputies = "mat-khau-quan-ly-2";
const wrong = "mat-khau-go-sai";
const passwords = [owners, baristas, deputies, wrong];

const product = "Bạc xỉu";

/** Dài hơn hai lần kiểm tra kết nối của app, mỗi lần cách nhau 10 giây và chờ trả lời tối đa 10 giây. */
const reconnect = { timeout: 45_000 };

const button = (page: Page, name: string) => page.getByRole("button", { name, exact: true });
const row = (page: Page, name: string) => page.getByRole("row", { name, exact: true });
const box = (page: Page, name: string) => page.getByRole("textbox", { name, exact: true });
const secret = (page: Page, name: string) => page.getByLabel(name, { exact: true });
const soldOut = (page: Page) => page.getByRole("switch", { name: `Hết hàng: ${product}` });

/** Mở app trên một máy mới. */
async function openMachine(browser: Browser, url: string): Promise<Page> {
  const context = await browser.newContext({ baseURL: url });
  const page = await context.newPage();
  await page.goto("/");
  return page;
}

/** Kiểm tra bố cục và trợ năng; lưu ảnh khi có thư mục E2E_SCREENSHOTS. */
async function look(page: Page, name: string): Promise<void> {
  const directory = process.env.E2E_SCREENSHOTS;
  await inspect(page, directory ? join(directory, `${test.info().project.name}-${name}`) : undefined);
}

async function addStaff(page: Page, name: string, username: string, password: string, role: string): Promise<void> {
  await button(page, "Thêm nhân viên").click();
  await box(page, "Tên hiển thị").fill(name);
  await box(page, "Tên đăng nhập").fill(username);
  await secret(page, "Mật khẩu").fill(password);
  await page.getByRole("checkbox", { name: role }).click();
  await button(page, "Lưu").click();
  await expect(row(page, name)).toBeVisible();
  await expect(button(page, "Lưu")).toBeHidden();
}

const prices = (server: Server) =>
  server.json<number[]>("SELECT json_agg(price ORDER BY position) FROM product_variants WHERE active");
const savedSoldOut = (server: Server) => server.json<boolean>("SELECT to_json(sold_out) FROM products");

/** Đi hết bước 1 như ở quán, trên một server riêng vì test này tắt nó. */
async function foundation(browser: Browser, server: Server, url: string): Promise<void> {
  await server.createManager("chuquan", "Chủ Quán", owners);
  const [owner, barista, deputy] = await Promise.all([
    openMachine(browser, url),
    openMachine(browser, url),
    openMachine(browser, url),
  ]);

  await test.step("quản lý đăng nhập", async () => {
    await signIn(owner, "chuquan", wrong);
    await expect(owner.getByRole("alert")).toHaveText("Tên đăng nhập hoặc mật khẩu không đúng");
    await secret(owner, "Mật khẩu").fill(owners);
    await button(owner, "Đăng nhập").click();
    // Màn đầu tiên là Bán hàng, khi quán chưa có món nào.
    for (const text of ["Chủ Quán", "Quản lý", "Đã kết nối", "Menu chưa có món nào"]) {
      await expect(owner.getByText(text, { exact: true })).toBeVisible();
    }
    await button(owner, "Menu").click();
    await expect(owner.getByText("Chưa có danh mục", { exact: true })).toBeVisible();
  });

  await test.step("quản lý tạo món", async () => {
    await button(owner, "Thêm danh mục").click();
    await box(owner, "Tên danh mục").fill("Cà phê");
    await button(owner, "Lưu").click();
    await expect(owner.getByText("Chưa có món", { exact: true })).toBeVisible();
    await button(owner, "Thêm món").click();
    await box(owner, "Tên món").fill(product);
    await owner.getByRole("combobox", { name: "Danh mục", exact: true }).click();
    await owner.getByRole("option", { name: "Cà phê" }).click();
    await box(owner, "Tên size 1").fill("M");
    await box(owner, "Giá size 1").fill("35.000");
    await button(owner, "Thêm size").click();
    await box(owner, "Tên size 2").fill("L");
    await box(owner, "Giá size 2").fill("45000");
    await button(owner, "Lưu").click();
    await expect(row(owner, product)).toContainText("Từ 35.000đ");
    await expect(button(owner, "Lưu")).toBeHidden();
    expect(await prices(server)).toEqual([35000, 45000]);
    await look(owner, "menu-quan-ly");
  });

  await test.step("quản lý tạo nhân viên", async () => {
    await button(owner, "Nhân viên").click();
    await addStaff(owner, "Lan", "lan", baristas, "Pha chế");
    await addStaff(owner, "Hoa", "hoa", deputies, "Quản lý");
    await look(owner, "nhan-vien");
  });

  await test.step("barista chỉ đổi được hết hàng", async () => {
    await signIn(barista, "lan", baristas);
    await expect(row(barista, product)).toBeVisible();
    for (const name of ["Nhân viên", "Thêm món", "Thêm danh mục", "Lưu"]) {
      await expect(button(barista, name)).toHaveCount(0);
    }
    await row(barista, product).getByText(product).click();
    await expect(barista.getByRole("heading", { name: "Sửa món" })).toHaveCount(0);
    await soldOut(barista).click();
    await expect.poll(() => savedSoldOut(server)).toBe(true);
    await expect(soldOut(barista)).toBeChecked();
    await look(barista, "menu-pha-che");
    await button(owner, "Menu").click();
    await expect(soldOut(owner)).toBeChecked();
  });

  await test.step("API từ chối barista", async () => refuseBarista(server, await tokenOf(barista), product));

  await test.step("quản lý đổi giá", async () => {
    await row(owner, product).getByText(product).click();
    await box(owner, "Giá size 1").fill("39.000");
    await button(owner, "Lưu").click();
    await expect(row(owner, product)).toContainText("Từ 39.000đ");
    expect(await prices(server)).toEqual([39000, 45000]);
  });

  let earlier = "";
  await test.step("tắt rồi bật lại server", async () => {
    const before = await snapshot(server);
    earlier = await server.logs();
    await server.down();
    await soldOut(barista).click();
    await expect(barista.getByText(`Chưa đổi được ${product}`)).toBeVisible(reconnect);
    await expect(barista.getByText("Mất kết nối")).toBeVisible(reconnect);
    await expect(soldOut(barista)).toBeChecked();
    await expect(owner.getByText("Mất kết nối")).toBeVisible(reconnect);
    await look(barista, "mat-ket-noi");

    await server.up();
    // Không ai bấm gì và không ai phải đăng nhập lại.
    for (const page of [owner, barista]) {
      await expect(page.getByText("Đã kết nối")).toBeVisible(reconnect);
      await expect(page.getByText(/có thể đã cũ/)).toBeHidden(reconnect);
      await expect(page.getByRole("dialog")).toHaveCount(0);
    }
    expect(await snapshot(server)).toBe(before);
    // Mở lại app trên máy của quản lý thì vào thẳng, không hỏi mật khẩu.
    await owner.request.post("/webhost/restart");
    await owner.reload();
    await signedIn(owner);
    await button(owner, "Menu").click();
    await expect(soldOut(owner)).toBeChecked();
    await soldOut(barista).click();
    await expect.poll(() => savedSoldOut(server)).toBe(false);
  });

  await test.step("thu hồi vai trò khi màn đang mở", async () => {
    await signIn(deputy, "hoa", deputies);
    await button(deputy, "Nhân viên").click();
    await row(deputy, "Lan").click();
    await box(deputy, "Tên hiển thị").fill("Lan Đổi Trộm");

    await button(owner, "Nhân viên").click();
    await row(owner, "Hoa").click();
    await owner.getByRole("checkbox", { name: "Thu ngân" }).click();
    await owner.getByRole("checkbox", { name: "Quản lý" }).click();
    await button(owner, "Lưu").click();
    await expect(owner.getByText("Đã lưu Hoa")).toBeVisible();

    await button(deputy, "Lưu").click();
    await expect(deputy.getByRole("alert")).toHaveText(
      "Bạn không còn quyền làm việc vừa gửi, nên việc đó chưa được thực hiện.",
    );
    await expect(button(deputy, "Nhân viên")).toHaveCount(0);
    await expect(box(deputy, "Tên hiển thị")).toHaveCount(0);
    // Giờ là thu ngân: về màn Bán hàng, và chỉ xem được menu.
    await button(deputy, "Menu").click();
    await expect(row(deputy, product)).toBeVisible();
    await expect(button(deputy, "Thêm món")).toHaveCount(0);
    await look(deputy, "mat-quyen");
    expect(await server.sql("SELECT display_name FROM users WHERE username = 'lan'")).toBe("Lan");
  });

  await test.step("khóa tài khoản đang dùng", async () => {
    await row(owner, "Lan").click();
    await button(owner, "Khóa tài khoản").click();
    const asking = owner.getByRole("alertdialog", { name: "Khóa tài khoản Lan (lan)?" });
    await expect(asking).toBeVisible();
    await look(owner, "hoi-khoa");
    await asking.getByRole("button", { name: "Khóa tài khoản" }).click();
    await expect(owner.getByText("Đã khóa tài khoản Lan")).toBeVisible();

    await soldOut(barista).click();
    const expired = barista.getByRole("dialog", { name: "Phiên đăng nhập đã hết hạn" });
    await expect(expired).toBeVisible();
    await look(barista, "het-phien");
    await expired.getByLabel("Mật khẩu", { exact: true }).fill(baristas);
    await expired.getByRole("button", { name: "Đăng nhập" }).click();
    await expect(expired.getByRole("alert")).toHaveText("Tên đăng nhập hoặc mật khẩu không đúng");
    await expired.getByRole("button", { name: "Đăng xuất" }).click();
    await expect(barista.getByText("Coffee POS")).toBeVisible();
    await expect(barista.getByText(product)).toHaveCount(0);
    expect(await savedSoldOut(server)).toBe(false);
  });

  await test.step("nhật ký", () => checkAudit(server, product, passwords));

  await test.step("log không có bí mật", async () => {
    const tokens = await Promise.all([owner, deputy].map(tokenOf));
    checkLogs(earlier + (await server.logs()), [...passwords, ...tokens]);
  });
}

test("đi hết bước 1 như ở quán", async ({ browser }) => {
  test.setTimeout(240_000);
  const server = await ownServer();
  const webhost = await startWebhost(process.env[shared.webhost] ?? "", server.url);
  try {
    await foundation(browser, server, webhost.url);
  } catch (error) {
    await test.info().attach("log của server", { body: await server.logs().catch(String) });
    throw error;
  } finally {
    await Promise.all(browser.contexts().map((context) => context.close()));
    await webhost.stop();
    await server.remove();
  }
});
