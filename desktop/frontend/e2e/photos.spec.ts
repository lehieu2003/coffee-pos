import { randomUUID } from "node:crypto";
import { expect, type Page, test } from "@playwright/test";
import type { components } from "../src/generated/api";
import { inspect, openApp, tokenOf } from "./app";
import { sharedServer } from "./server";

type Product = components["schemas"]["Product"];

const button = (page: Page, name: string) => page.getByRole("button", { name, exact: true });
const field = (page: Page) => page.getByRole("group", { name: "Ảnh", exact: true });

/** Gọi API với phiên của app. */
async function caller(page: Page) {
  const token = await tokenOf(page);
  return (method: string, path: string, body?: unknown) =>
    fetch(sharedServer().url + path, {
      method,
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
}

/** Ảnh do trình duyệt tự vẽ, đủ nhiễu để file lớn hơn 2 MB: giới hạn của Caddy cho các API khác. */
async function draw(page: Page, type: string): Promise<Buffer> {
  const base64 = await page.evaluate(async (kind) => {
    const canvas = document.createElement("canvas");
    canvas.width = 2400;
    canvas.height = 1600;
    const context = canvas.getContext("2d");
    if (!context) throw new Error("không vẽ được");
    const pixels = context.createImageData(canvas.width, canvas.height);
    for (let at = 0; at < pixels.data.length; at += 65_536) {
      crypto.getRandomValues(pixels.data.subarray(at, Math.min(at + 65_536, pixels.data.length)));
    }
    for (let i = 3; i < pixels.data.length; i += 4) pixels.data[i] = 255;
    context.putImageData(pixels, 0, 0);
    return canvas.toDataURL(kind, 0.95).split(",")[1] ?? "";
  }, type);
  return Buffer.from(base64, "base64");
}

test("thêm, đổi và bỏ ảnh của món, qua Caddy và server thật", async ({ page }) => {
  await openApp(page);
  const call = await caller(page);
  const tag = randomUUID().slice(0, 8);
  const category = (await (
    await call("POST", "/v1/categories", { name: `Ảnh ${tag}`, position: 1, active: true })
  ).json()) as { id: string };
  const product = (await (
    await call("POST", "/v1/products", {
      name: `Bạc xỉu ${tag}`,
      category_id: category.id,
      description: "",
      position: 0,
      active: true,
      modifier_group_ids: [],
      variants: [{ name: "M", price: 35_000, position: 0, active: true }],
    })
  ).json()) as Product;
  const latest = async () => {
    const { products } = (await (await call("GET", "/v1/menu")).json()) as { products: Product[] };
    return products.find(({ id }) => id === product.id);
  };
  const edit = async () => {
    await page.getByRole("row", { name: product.name }).click();
    await expect(field(page)).toBeVisible();
  };
  await page.reload();
  // Test khác có thể đang thêm hàng trăm món vào cùng server, và inspect chậm theo số hàng.
  await page.getByRole("searchbox", { name: "Tìm món" }).fill(product.name);
  await expect(page.getByRole("switch")).toHaveCount(1);
  await edit();
  await field(page).scrollIntoViewIfNeeded();
  await inspect(page);

  const photo = await draw(page, "image/jpeg");
  expect(photo.length).toBeGreaterThan(2_500_000);
  const input = field(page).locator("input[type=file]");
  await input.setInputFiles({ name: "IMG_1.HEIC", mimeType: "image/heic", buffer: Buffer.from("x") });
  await expect(field(page).getByRole("alert")).toContainText("Tương thích nhất");
  await inspect(page);
  await input.setInputFiles({ name: "a.jpg", mimeType: "image/jpeg", buffer: photo });
  await expect(field(page).locator("img")).toBeVisible();
  await inspect(page);
  await button(page, "Lưu").click();
  await expect(page.getByText(`Đã lưu ${product.name}`)).toBeVisible();
  const first = await latest();
  expect(first).toMatchObject({ version: 2, image_id: expect.any(String) });

  await edit();
  const size = () =>
    field(page)
      .locator("img")
      .evaluate((img: HTMLImageElement) => [img.naturalWidth, img.naturalHeight]);
  await expect.poll(size).toEqual([800, 533]);
  await input.setInputFiles({ name: "b.png", mimeType: "image/png", buffer: Buffer.from("không phải ảnh") });
  await expect(field(page).getByRole("alert")).toContainText("Không mở được ảnh này");
  await field(page).getByRole("button", { name: "Bỏ ảnh" }).click();
  await inspect(page);
  await page.getByRole("alertdialog").getByRole("button", { name: "Bỏ ảnh" }).click();
  await expect(field(page).locator("img")).toHaveCount(0);
  await button(page, "Lưu").click();
  // Thông báo của lần lưu trước có thể còn trên màn hình, nên hỏi thẳng server.
  await expect.poll(async () => (await latest())?.version).toBe(3);
  await expect(field(page)).toHaveCount(0);
  expect((await latest())?.image_id).toBeUndefined();
  expect((await call("GET", `/v1/product-images/${first?.image_id}`)).status).toBe(404);
});
