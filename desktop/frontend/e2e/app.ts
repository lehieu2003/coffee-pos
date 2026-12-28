import { randomUUID } from "node:crypto";
import { expect, type Locator, type Page } from "@playwright/test";
import axe from "axe-core";
import { password, sharedServer } from "./server";

export const sizes = [
  { width: 1280, height: 800 },
  { width: 1024, height: 720 },
] as const;

/** Tạo một quản lý riêng cho một test, vì các test chạy song song trên cùng server. */
export async function newManager(name = "Lan"): Promise<string> {
  const username = `u${randomUUID().slice(0, 8)}`;
  await sharedServer().createManager(username, name);
  return username;
}

export async function signIn(page: Page, username: string, secret = password): Promise<void> {
  await page.getByLabel("Tên đăng nhập").fill(username);
  await page.getByLabel("Mật khẩu", { exact: true }).fill(secret);
  await page.getByRole("button", { name: "Đăng nhập" }).click();
}

export const signedIn = (page: Page) => expect(page.getByRole("button", { name: "Đăng xuất" })).toBeVisible();

/** Mở app với một quản lý mới. */
export async function openApp(page: Page, name?: string): Promise<string> {
  const username = await newManager(name);
  await page.goto("/");
  await signIn(page, username);
  await signedIn(page);
  return username;
}

/** Token phiên mà app đã cất trong kho khóa. */
export async function tokenOf(page: Page): Promise<string> {
  const token = await (await page.request.get("/webhost/token")).text();
  expect(token).not.toBe("");
  return token;
}

/** Tạo dữ liệu bằng API, với quyền của quản lý đang mở app. */
export async function creator(page: Page) {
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

/** Gấp đôi cỡ chữ của app, như khi hệ điều hành đặt chữ to. */
export const doubleText = (page: Page) =>
  page.evaluate(() => {
    const root = document.documentElement;
    const names = ["small", "body", "heading", "title"].flatMap((n) => [`--text-${n}`, `--text-${n}--line-height`]);
    const doubled = names.map((n) => [n, Number.parseFloat(getComputedStyle(root).getPropertyValue(n))] as const);
    for (const [name, size] of doubled) root.style.setProperty(name, `${size * 2}px`);
  });

/** Không có gì sai về trợ năng và bố cục ở mọi cỡ cửa sổ, sáng và tối. `picture` là đầu tên file ảnh cần lưu. */
export async function inspect(page: Page, picture?: string): Promise<void> {
  await page.evaluate(axe.source);
  for (const colorScheme of ["light", "dark"] as const) {
    for (const size of sizes) {
      await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
      await page.setViewportSize(size);
      const found = await page.evaluate(async () => {
        // Đổi sáng tối cũng chuyển màu dần, nên chờ màu cuối cùng rồi mới đo.
        await new Promise((next) => requestAnimationFrame(() => requestAnimationFrame(next)));
        await Promise.allSettled(document.getAnimations().map((a) => a.finished));
        const { violations } = await (window as unknown as { axe: typeof axe }).axe.run(document);
        const visible = [...document.querySelectorAll<HTMLElement>("button, input, textarea, [role=combobox]")].filter(
          (e) => e.offsetParent !== null,
        );
        const outside = (e: HTMLElement) => {
          const r = e.getBoundingClientRect();
          return r.left < 0 || r.right > innerWidth;
        };
        return {
          axe: violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.html).join(" | ")}`),
          low: visible.filter((e) => e.getBoundingClientRect().height < 44).map((e) => e.outerHTML),
          outside: visible.filter(outside).map((e) => e.outerHTML),
          sideways: document.documentElement.scrollWidth > innerWidth,
        };
      });
      if (picture) await page.screenshot({ path: `${picture}-${size.width}-${colorScheme}.png` });
      expect(found, `${colorScheme}, ${size.width}×${size.height}`).toEqual({
        axe: [],
        low: [],
        outside: [],
        sideways: false,
      });
    }
  }
  await page.setViewportSize(sizes[0]);
  await page.emulateMedia({ colorScheme: "light" });
}

/** Phần nhìn thấy đủ để bấm: gần hết bề ngang và cao ít nhất 44, vì hàng chữ to có thể cao hơn cả vùng cuộn. */
const isReachable = (control: Locator) =>
  control.evaluate(
    (element) =>
      new Promise<boolean>((done) => {
        const observer = new IntersectionObserver(([entry]) => {
          observer.disconnect();
          if (!entry) return;
          const { intersectionRect: seen, boundingClientRect: whole } = entry;
          done(seen.width >= whole.width * 0.9 && seen.height >= Math.min(44, whole.height * 0.9));
        });
        observer.observe(element);
      }),
  );

/** Mọi nút, ô nhập và công tắc trong `area` đều cuộn đến được bằng con lăn chuột, và không gì tràn ngang. */
export async function reachByWheel(page: Page, area: Locator): Promise<void> {
  const view = page.viewportSize() ?? sizes[0];
  const place = await area.boundingBox();
  if (!place) throw new Error("vùng cần cuộn không hiện");
  await page.mouse.move((place.x + Math.min(place.x + place.width, view.width)) / 2, view.height / 2);
  for (const control of await area
    .locator("button, input, textarea, [role=combobox]")
    .filter({ visible: true })
    .all()) {
    const what = await control.evaluate((e) => e.getAttribute("aria-label") ?? (e.textContent || e.outerHTML));
    let tries = 0;
    await expect(async () => {
      // Các nút được duyệt từ trên xuống, nên thường chỉ cần cuộn tiếp. Quá nửa số lần mà chưa thấy thì tìm lại từ đầu.
      if (tries === 40) await page.mouse.wheel(0, -5000);
      else if (tries > 0) await page.mouse.wheel(0, 80);
      tries++;
      expect(await isReachable(control)).toBe(true);
    }, what).toPass({ timeout: 10_000, intervals: [10] });
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
}
