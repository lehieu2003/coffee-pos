import { randomUUID } from "node:crypto";
import { expect, type Locator, type Page, test } from "@playwright/test";
import type { components } from "../src/generated/api";
import { doubleText, inspect, openApp, reachByWheel, sizes, tokenOf } from "./app";
import { password, sharedServer } from "./server";

type Schemas = components["schemas"];

/** Tên dài nhất mà server nhận: có dấu cách, và một từ liền. */
const long = "Nguyễn Thị Phương ".repeat(6).slice(0, 99).trim();
const unbroken = "Ươ".repeat(50);

const button = (page: Page, name: string) => page.getByRole("button", { name, exact: true });

/** Tạo dữ liệu bằng API, với quyền của quản lý đang mở app. */
async function creator(page: Page) {
  const token = await tokenOf(page);
  return async <T>(path: string, body: unknown): Promise<T> => {
    const response = await fetch(sharedServer().url + path, {
      method: "POST",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    expect(response.status, `${path}: ${await response.clone().text()}`).toBe(201);
    return (await response.json()) as T;
  };
}

/** Danh mục riêng của một test, có một món tên dài và `count` món khác, rồi mở lại màn Menu ở danh mục đó. */
async function openMenu(page: Page, count: number): Promise<string> {
  await openApp(page);
  const create = await creator(page);
  const category = `Cà phê ${randomUUID().slice(0, 8)}`;
  const { id } = await create<Schemas["Category"]>("/v1/categories", { name: category, position: 1, active: true });
  const group = await create<Schemas["ModifierGroup"]>("/v1/modifier-groups", {
    name: `${unbroken.slice(0, 90)}${category.slice(-8)}`,
    min_select: 0,
    max_select: 1,
    active: true,
    modifiers: [{ name: long, price: 100_000_000, position: 0, active: true }],
  });
  const product = (name: string, price: number) =>
    create("/v1/products", {
      name,
      category_id: id,
      description: "",
      position: 0,
      active: true,
      modifier_group_ids: [group.id],
      variants: [{ name: "M", price, position: 0, active: true }],
    });
  await product(`${unbroken.slice(0, 90)} ${category.slice(-8)}`, 100_000_000);
  for (let i = 0; i < count; i += 10) {
    const names = Array.from({ length: Math.min(10, count - i) }, (_, j) => String(i + j + 1).padStart(3, "0"));
    await Promise.all(names.map((n) => product(`Món ${n} ${category.slice(-8)}`, 35_000)));
  }
  await page.reload();
  await button(page, "Menu").click();
  await button(page, category).click();
  await expect(page.getByText(`${count + 1} món`)).toBeVisible();
  return category.slice(-8);
}

const overlaps = async (a: Locator, b: Locator) => {
  const [p, q] = await Promise.all([a.boundingBox(), b.boundingBox()]);
  if (!p || !q) throw new Error("phần tử không hiện");
  return p.x < q.x + q.width && q.x < p.x + p.width && p.y < q.y + q.height && q.y < p.y + p.height;
};

test("menu 300 món: không tràn, cuộn được đến món cuối, và mở món kế không chậm", async ({ page }) => {
  test.setTimeout(90_000);
  const tag = await openMenu(page, 299);
  await inspect(page);
  const rows = page.getByRole("grid", { name: "Danh sách món" }).getByRole("row");
  await expect(rows).toHaveCount(301);
  const name = `${unbroken.slice(0, 90)} ${tag}`;
  await page.getByRole("row", { name }).click();
  await expect(button(page, "Lưu")).toBeInViewport({ ratio: 1 });
  await inspect(page);

  await page.getByRole("row", { name: `Món 150 ${tag}` }).click();
  await page.keyboard.press("End");
  await expect(rows.last()).toBeInViewport({ ratio: 0.99 });
  // Thời gian từ phím mũi tên đến khi form của món kế hiện ra và khung hình đó đã vẽ.
  const times = await page.evaluate(async () => {
    const out: number[] = [];
    for (let i = 0; i < 10; i++) {
      const start = performance.now();
      document.activeElement?.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowUp", bubbles: true }));
      await new Promise((next) => requestAnimationFrame(() => setTimeout(next)));
      out.push(performance.now() - start);
    }
    return out.sort((a, b) => a - b);
  });
  const median = Math.round(times[5] ?? 0);
  test
    .info()
    .annotations.push({ type: "mở món kế", description: `${median} ms, chậm nhất ${Math.round(times[9] ?? 0)} ms` });
  expect(median).toBeLessThan(200);
});

test("form món và nhóm: không tràn, lỗi nằm cạnh Lưu, nhãn hiện khi quay lại ô", async ({ page }) => {
  await openMenu(page, 3);
  await page.setViewportSize(sizes[1]);
  await button(page, "Thêm món").click();
  await button(page, "Thêm size").click();
  await button(page, "Lưu").click();
  await expect(page.getByText("Nhập tên món")).toBeInViewport({ ratio: 1 });
  await inspect(page);
  await page.setViewportSize(sizes[1]);

  // Từ nút cuối cùng đi ngược lên: ô nào nhận focus thì nhãn của ô đó cũng phải thấy.
  await button(page, "Hủy").focus();
  for (let i = 0; i < 30; i++) {
    await page.keyboard.press("Shift+Tab");
    const hidden = await page.evaluate(() => {
      const active = document.activeElement;
      const label = active instanceof HTMLInputElement && active.type !== "checkbox" ? active.labels?.[0] : undefined;
      const pane = active?.closest("[data-detail] .overflow-y-auto");
      if (!label || !pane) return "";
      return label.getBoundingClientRect().top < pane.getBoundingClientRect().top - 1 ? label.textContent : "";
    });
    expect(hidden, "nhãn bị che").toBe("");
  }

  // Lỗi chung nằm ngay trên nút Lưu và luôn thấy.
  await page.getByRole("textbox", { name: "Tên món" }).fill("Thử");
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Bỏ thay đổi" }).click();
  await page.getByRole("row", { name: /^Món 001/ }).click();
  await page.getByRole("textbox", { name: "Giá size 1" }).fill("41.000");
  await page.route("**/pos/v1/**", (route) => route.abort());
  await button(page, "Lưu").click();
  const said = page.getByRole("alert").filter({ hasText: "chưa chắc đã lưu" });
  await expect(said).toBeInViewport({ ratio: 1 });
  await expect(button(page, "Lưu")).toBeInViewport({ ratio: 1 });
  await expect(button(page, "Lưu")).toBeFocused();
  await page.unroute("**/pos/v1/**");

  await button(page, "Đóng").click();
  await page.getByRole("button", { name: "Bỏ thay đổi" }).click();
  await page.getByRole("tab", { name: "Nhóm tùy chọn" }).click();
  await inspect(page);
  await page.getByRole("button", { name: /^Sửa/ }).first().click();
  await inspect(page);
});

test("nhân viên: tên dài và nhiều người không tràn, Lưu luôn thấy, hộp hỏi vừa cửa sổ", async ({ page }) => {
  const tag = randomUUID().slice(0, 6);
  await openApp(page, "Chủ Quán");
  const create = await creator(page);
  const all: Schemas["Role"][] = ["cashier", "barista", "server", "manager"];
  const people = [
    { display_name: long, username: `${tag}${"a".repeat(44)}`, roles: all },
    { display_name: unbroken, username: `${tag}-lien`, roles: all },
    // Băm mật khẩu tốn thời gian của server, nên chỉ đủ người để bảng phải cuộn.
    ...Array.from({ length: 16 }, (_, i) => ({
      display_name: `Nhân viên ${i}`,
      username: `${tag}-${i}`,
      roles: ["server"] satisfies Schemas["Role"][],
    })),
  ];
  for (let i = 0; i < people.length; i += 2) {
    await Promise.all(people.slice(i, i + 2).map((person) => create("/v1/staff", { ...person, password })));
  }
  await button(page, "Nhân viên").click();
  await page.getByRole("searchbox", { name: "Tìm nhân viên" }).fill(tag);
  await expect(page.getByText("Đang làm việc (18)")).toBeVisible();
  await inspect(page);
  await page.getByRole("row", { name: unbroken }).click();
  await inspect(page);
  await expect(button(page, "Lưu")).toBeInViewport({ ratio: 1 });
  await button(page, "Khóa tài khoản").click();
  await inspect(page);
  await page.getByRole("alertdialog").getByRole("button", { name: "Khóa tài khoản" }).click();
  // Hàng chuyển xuống nhóm cuối, và bảng cuộn theo.
  const locked = page.getByRole("row", { name: `${unbroken}, đã khóa` });
  await expect(locked).toBeFocused();
  await expect(locked).toBeInViewport({ ratio: 0.99 });

  await button(page, "Đóng").click();
  await button(page, "Thêm nhân viên").click();
  await button(page, "Lưu").click();
  await inspect(page);
});

for (const size of sizes) {
  test(`lời báo không che nút nào ở ${size.width}×${size.height}`, async ({ page }) => {
    const tag = await openMenu(page, 2);
    await page.setViewportSize(size);
    await page.getByRole("row", { name: `Món 002 ${tag}` }).click();
    // Máy chủ mất kết nối: công tắc báo lỗi, và danh sách mời tải lại.
    await page.route("**/pos/v1/**", (route) => route.abort());
    await page.getByRole("switch", { name: `Hết hàng: Món 001 ${tag}` }).click();
    const toast = page.getByText(`Chưa đổi được Món 001 ${tag}`).locator("..");
    await expect(toast).toBeVisible();
    await expect(button(page, "Thử lại")).toBeVisible();
    for (const name of ["Thử lại", "Thêm món", "Đóng", "Lưu"]) {
      expect(await overlaps(toast, button(page, name)), name).toBe(false);
    }
  });
}

test("chữ gấp đôi ở 1024×720: chữ của mọi nút nằm gọn trong nút", async ({ page }) => {
  const tag = await openMenu(page, 2);
  await doubleText(page);
  await page.setViewportSize(sizes[1]);
  const spilled = () =>
    page.evaluate(() =>
      [...document.querySelectorAll("button")]
        .filter((e) => e.offsetParent !== null && (e.scrollWidth > e.clientWidth || e.scrollHeight > e.clientHeight))
        .map((e) => e.textContent),
    );
  await expect(button(page, "Sửa danh mục")).toBeVisible();
  expect(await spilled()).toEqual([]);
  await page.getByRole("row", { name: `Món 001 ${tag}` }).click();
  expect(await spilled()).toEqual([]);
  await button(page, "Nhân viên").click();
  await button(page, "Thêm nhân viên").click();
  expect(await spilled()).toEqual([]);
});

test("chữ gấp đôi ở 512×360: cuộn chuột tới được mọi nút của hai màn", async ({ page }) => {
  test.setTimeout(90_000);
  const tag = await openMenu(page, 2);
  await doubleText(page);
  await page.setViewportSize({ width: 512, height: 360 });
  const main = page.getByRole("main");
  await reachByWheel(page, main);
  await page.getByRole("row", { name: `Món 001 ${tag}` }).focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Sửa món" })).toBeVisible();
  await reachByWheel(page, main);
  await button(page, "Đóng").click();
  await button(page, "Nhân viên").click();
  await expect(page.getByRole("grid", { name: "Nhân viên" })).toBeVisible();
  await button(page, "Thêm nhân viên").click();
  await reachByWheel(page, main);
});
