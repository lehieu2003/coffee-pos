import { randomUUID } from "node:crypto";
import { expect, type Page, test } from "@playwright/test";
import { openApp, signedIn, signIn } from "./app";
import { sharedServer } from "./server";

interface Host {
  mygo: {
    call(name: string): Promise<{ visit: number }>;
    on(name: string, listener: (change: { topics: string[]; visit: number }) => void): void;
  };
  changes: { topics: string[]; visit: number }[];
}

/** Mở app bằng một quản lý mới, và ghi lại mọi sự kiện `changed` từ trước khi đăng nhập. */
async function open(page: Page): Promise<string> {
  await page.addInitScript(() => {
    addEventListener("DOMContentLoaded", () => {
      const host = window as unknown as Host;
      host.changes = [];
      host.mygo.on("changed", (change) => host.changes.push(change));
    });
  });
  const username = await openApp(page);
  // Luồng vừa nối thì mọi nhóm được báo.
  await expect.poll(() => topics(page)).toEqual(["menu", "orders", "settings", "shifts"]);
  return username;
}

/** Các nhóm đã được báo, không lặp. */
const topics = (page: Page) =>
  page.evaluate(() => [...new Set((window as unknown as Host).changes.flatMap((c) => c.topics))].sort());

const forget = (page: Page) =>
  page.evaluate(() => {
    (window as unknown as Host).changes = [];
  });

/** Thêm một danh mục từ trang, đúng đường mà platform/api.ts dùng. */
const addCategory = (page: Page, called: string = randomUUID()) =>
  page.evaluate(async (name) => {
    const { visit } = await (window as unknown as Host).mygo.call("Session.State");
    const response = await fetch("pos://localhost/v1/categories", {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Pos-Visit": String(visit) },
      body: JSON.stringify({ name, position: 0, active: true }),
    });
    return response.status;
  }, called);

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
  await signedIn(page);
  await expect.poll(() => topics(page)).toEqual(["menu", "orders", "settings", "shifts"]);
  await context.close();
});

test("phiên bị thu hồi khi app đang để yên thì hộp đăng nhập lại tự hiện", async ({ page }) => {
  const username = await open(page);
  await sharedServer().sql(
    `DELETE FROM sessions USING users WHERE sessions.user_id = users.id AND users.username = '${username}'`,
  );
  await expect(page.getByRole("dialog", { name: "Phiên đăng nhập đã hết hạn" })).toBeVisible({ timeout: 20_000 });
});

test("máy khác thêm danh mục thì màn Menu đang mở tự có", async ({ page, browser }) => {
  await open(page);
  await page.getByRole("button", { name: "Menu", exact: true }).click();
  const context = await browser.newContext();
  const other = await context.newPage();
  await open(other);
  const name = `Danh mục ${randomUUID().slice(0, 8)}`;
  expect(await addCategory(other, name)).toBe(201);
  await expect(page.getByRole("button", { name })).toBeVisible({ timeout: 3000 });
  await context.close();
});

test("hộp đăng nhập lại tự hiện lúc đang gõ thì ô mật khẩu vẫn trống", async ({ page }) => {
  const username = await open(page);
  await page.getByRole("button", { name: "Menu", exact: true }).click();
  await page.getByRole("button", { name: "Thêm danh mục" }).first().click();
  const input = page.getByRole("textbox", { name: "Tên danh mục" });
  await input.click();
  await sharedServer().sql(
    `DELETE FROM sessions USING users WHERE sessions.user_id = users.id AND users.username = '${username}'`,
  );
  const dialog = page.getByRole("dialog", { name: "Phiên đăng nhập đã hết hạn" });
  await expect(async () => {
    await page.keyboard.type("abc", { delay: 50 });
    expect(await dialog.isVisible()).toBe(true);
  }).toPass({ timeout: 20_000, intervals: [50] });
  await page.keyboard.type("def ", { delay: 50 });
  const secret = dialog.getByLabel("Mật khẩu", { exact: true });
  await expect(secret).toHaveValue("");
  await expect(secret).toBeFocused();
  await expect(secret).toHaveValue("");
});
