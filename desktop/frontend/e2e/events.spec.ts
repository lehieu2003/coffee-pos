import { randomUUID } from "node:crypto";
import { expect, type Page, test } from "@playwright/test";
import { createManager, password, sql } from "./stack";

interface Host {
  mygo: {
    call(name: string): Promise<{ visit: number }>;
    on(name: string, listener: (change: { topics: string[]; visit: number }) => void): void;
  };
  changes: { topics: string[]; visit: number }[];
}

/** Mở app, ghi lại mọi sự kiện `changed`, rồi đăng nhập bằng một quản lý mới. */
async function open(page: Page): Promise<string> {
  const username = `u${randomUUID().slice(0, 8)}`;
  await createManager(username, "Lan");
  await page.goto("/");
  await page.evaluate(() => {
    const host = window as unknown as Host;
    host.changes = [];
    host.mygo.on("changed", (change) => host.changes.push(change));
  });
  await signIn(page, username);
  // Luồng vừa nối thì mọi nhóm được báo.
  await expect.poll(() => topics(page)).toEqual(["menu", "orders", "settings", "shifts"]);
  return username;
}

async function signIn(page: Page, username: string): Promise<void> {
  await page.getByLabel("Tên đăng nhập").fill(username);
  await page.getByLabel("Mật khẩu", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Đăng nhập" }).click();
  await expect(page.getByRole("button", { name: "Đăng xuất" })).toBeVisible();
}

/** Các nhóm đã được báo, không lặp. */
const topics = (page: Page) =>
  page.evaluate(() => [...new Set((window as unknown as Host).changes.flatMap((c) => c.topics))].sort());

const forget = (page: Page) =>
  page.evaluate(() => {
    (window as unknown as Host).changes = [];
  });

/** Thêm một danh mục từ trang, đúng đường mà lib/api.ts dùng. */
const addCategory = (page: Page) =>
  page.evaluate(async (name) => {
    const { visit } = await (window as unknown as Host).mygo.call("Session.State");
    const response = await fetch("pos://localhost/v1/categories", {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Pos-Visit": String(visit) },
      body: JSON.stringify({ name, position: 0, active: true }),
    });
    return response.status;
  }, randomUUID());

// Yêu cầu đi qua Caddy thật của deploy/, nên test này cũng cho biết proxy không giữ sự kiện lại.
test("máy này ghi thì máy khác được báo ngay", async ({ page, browser }) => {
  await open(page);
  const context = await browser.newContext();
  const other = await context.newPage();
  await open(other);
  await forget(page);
  await forget(other);
  expect(await addCategory(other)).toBe(201);
  for (const each of [page, other]) {
    await expect.poll(() => topics(each), { timeout: 3000 }).toContain("menu");
  }
  await context.close();
});

test("đăng xuất thì ngừng nghe, đăng nhập lại thì nghe tiếp", async ({ page, browser }) => {
  const username = await open(page);
  await page.getByRole("button", { name: "Đăng xuất" }).click();
  await expect(page.getByLabel("Tên đăng nhập")).toBeVisible();
  await forget(page);
  const context = await browser.newContext();
  const other = await context.newPage();
  await open(other);
  expect(await addCategory(other)).toBe(201);
  await expect.poll(() => topics(other)).toContain("menu");
  expect(await topics(page)).toEqual([]);

  await signIn(page, username);
  await expect.poll(() => topics(page)).toEqual(["menu", "orders", "settings", "shifts"]);
  await context.close();
});

test("phiên bị thu hồi khi app đang để yên thì hộp đăng nhập lại tự hiện", async ({ page }) => {
  const username = await open(page);
  await sql(`DELETE FROM sessions USING users WHERE sessions.user_id = users.id AND users.username = '${username}'`);
  await expect(page.getByRole("dialog", { name: "Phiên đăng nhập đã hết hạn" })).toBeVisible({ timeout: 20_000 });
});
