import { randomUUID } from "node:crypto";
import { expect, type Page, test } from "@playwright/test";
import type { components } from "../src/generated/api";
import { creator, doubleText, inspect, openApp, reachByWheel, sizes, tokenOf } from "./app";
import { sharedServer } from "./server";

type Schemas = components["schemas"];

/** Tên dài nhất mà server nhận, là một từ liền. */
const unbroken = "Ươ".repeat(50);

const button = (page: Page, name: string | RegExp) =>
  page.getByRole("button", typeof name === "string" ? { name, exact: true } : { name });
const lines = (page: Page) => page.getByRole("list", { name: "Món trong đơn" }).getByRole("listitem");
const total = (page: Page) => page.getByRole("status", { name: "Tổng tiền" });
const reason = (page: Page) => page.getByRole("status", { name: "Lý do chưa thu được tiền" });

/** Mở ca của quán khi chưa có. Cả server chỉ có một ca, nên các test chạy song song dùng chung nó. */
async function openShift(page: Page): Promise<void> {
  const token = await tokenOf(page);
  const response = await fetch(`${sharedServer().url}/v1/shifts`, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${token}`,
      "Content-Type": "application/json",
      "Idempotency-Key": randomUUID(),
    },
    body: JSON.stringify({ opening_cash: 500_000 } satisfies Schemas["ShiftOpen"]),
  });
  expect([201, 409]).toContain(response.status);
}

/**
 * Mở màn bán hàng với một danh mục riêng, chỉ thấy món của danh mục đó: menu thật của server được lọc trước khi đến
 * trang, vì các test khác cũng thêm món vào cùng server.
 */
async function openSales(page: Page, products: (tag: string, groups: string[]) => Partial<Schemas["ProductCreate"]>[]) {
  await openApp(page);
  await openShift(page);
  const create = await creator(page);
  const tag = randomUUID().slice(0, 8);
  const { id } = await create<Schemas["Category"]>("/v1/categories", { name: `Món ${tag}`, position: 1, active: true });
  const option = (name: string, price: number, position: number) => ({ name, price, position, active: true });
  const sugar = await create<Schemas["ModifierGroup"]>("/v1/modifier-groups", {
    name: `Đường ${tag}`,
    min_select: 1,
    max_select: 1,
    active: true,
    modifiers: [option("50% đường", 0, 0), option("100% đường", 0, 1)],
  });
  const topping = await create<Schemas["ModifierGroup"]>("/v1/modifier-groups", {
    name: `Topping ${tag}`,
    min_select: 0,
    max_select: 2,
    active: true,
    modifiers: [option("Trân châu", 5000, 0), option(unbroken, 100_000_000, 1)],
  });
  const made: Schemas["Product"][] = [];
  const wanted = products(tag, [sugar.id, topping.id]).map((product, position) => ({
    category_id: id,
    description: "",
    position,
    active: true,
    modifier_group_ids: [],
    variants: [option("M", 35_000, 0)],
    ...product,
  }));
  for (let i = 0; i < wanted.length; i += 10) {
    // oxlint-disable-next-line no-await-in-loop -- Mỗi lượt mười món, để không dồn cả trăm yêu cầu cùng lúc.
    made.push(
      ...(await Promise.all(wanted.slice(i, i + 10).map((p) => create<Schemas["Product"]>("/v1/products", p)))),
    );
  }
  await page.route("**/v1/menu*", async (route) => {
    const response = await route.fetch();
    if (!response.ok()) return route.fulfill({ response });
    const menu = (await response.json()) as Schemas["Menu"];
    return route.fulfill({
      response,
      json: {
        ...menu,
        categories: menu.categories.filter((c) => c.id === id),
        products: menu.products.filter((p) => p.category_id === id),
      },
    });
  });
  await page.reload();
  await expect(button(page, `Món ${tag}`)).toBeVisible();
  return { tag, made };
}

const sizesOf = (...prices: number[]) =>
  prices.map((price, position) => ({ name: ["M", "L"][position] ?? "XL", price, position, active: true }));

/** Ngừng bấm đủ lâu để lần bấm sau không bị coi là bấm đúp. */
const pause = (page: Page) => page.waitForTimeout(600);

test("bấm dồn ở một chỗ không bỏ nhầm món kế, và hoàn tác được", async ({ page }) => {
  const { tag } = await openSales(page, (t) => ["A", "B", "C"].map((n) => ({ name: `Trà ${n} ${t}` })));
  for (const name of ["A", "A", "A", "B", "C"]) {
    // oxlint-disable-next-line no-await-in-loop -- Từng thao tác của người dùng.
    await button(page, new RegExp(`^Trà ${name} ${tag}`)).click();
  }
  await expect(total(page)).toHaveText("175.000đ");
  /** Bấm liên tiếp ở đúng một điểm, như ngón tay, dù nút ở đó đổi thành nút khác. */
  const tap = async (name: string, times: number) => {
    const box = await button(page, name).boundingBox();
    if (!box) throw new Error(`không thấy ${name}`);
    for (let i = 0; i < times; i++) {
      // oxlint-disable-next-line no-await-in-loop
      await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2, { delay: 20 });
      // oxlint-disable-next-line no-await-in-loop
      await page.waitForTimeout(100);
    }
  };
  await tap(`Bớt một Trà A ${tag}`, 6);
  await expect(total(page)).toHaveText("105.000đ");
  await pause(page);
  await tap(`Bỏ Trà A ${tag}`, 3);
  await expect(page.getByText(`Đã bỏ Trà A ${tag}`)).toBeVisible();
  await expect(total(page)).toHaveText("70.000đ");
  await inspect(page);
  await pause(page);
  await button(page, `Hoàn tác bỏ Trà A ${tag}`).click();
  await expect(lines(page)).toHaveCount(3);
  await expect(lines(page).first()).toContainText(`Trà A ${tag}`);
});

test("chọn món, sửa, báo giá, lưu chờ, lấy lại, và mở lại app còn đơn", async ({ page }) => {
  const { tag, made } = await openSales(page, (t, groups) => [
    { name: `Cà phê sữa đá ${t}`, variants: sizesOf(29_000) },
    { name: `Trà đào ${t}`, variants: sizesOf(40_000, 50_000), modifier_group_ids: groups },
  ]);
  // Món đơn giản: một chạm.
  await button(page, new RegExp(`^Cà phê sữa đá ${tag}`)).click();
  await expect(total(page)).toHaveText("29.000đ");

  // Trong lúc báo giá lại, dòng của đơn và nút thu tiền đứng yên dưới ngón tay.
  const places = () =>
    Promise.all([lines(page).first(), button(page, "Thu tiền (F9)")].map((element) => element.boundingBox()));
  const before = await places();
  let answer = () => {};
  const held = new Promise<void>((done) => (answer = done));
  await page.route("**/v1/orders/quote*", (route) => held.then(() => route.continue()));
  await lines(page)
    .first()
    .getByRole("button", { name: /^Thêm một/ })
    .click();
  await expect(reason(page)).toHaveText("Đang tính tiền");
  await expect(total(page)).toHaveText("");
  expect(await places()).toEqual(before);
  answer();
  await expect(total(page)).toHaveText("58.000đ");
  await page.unroute("**/v1/orders/quote*");
  await lines(page)
    .first()
    .getByRole("button", { name: /^Bớt một/ })
    .click();
  await expect(total(page)).toHaveText("29.000đ");

  await button(page, new RegExp(`^Trà đào ${tag}`)).click();
  await button(page, /^L 50.000đ/).click();
  await button(page, "Thêm vào đơn").click();
  await expect(page.getByRole("alert")).toContainText(`Còn thiếu: Đường ${tag}`);
  await button(page, "50% đường").click();
  await button(page, /^Trân châu/).click();
  await page.getByRole("textbox", { name: "Ghi chú" }).fill("ít đá");
  await button(page, "Thêm vào đơn").click();
  await expect(total(page)).toHaveText("84.000đ");
  await expect(button(page, new RegExp(`^Trà đào ${tag}`))).toBeFocused();

  // Sửa: đổi size và số lượng.
  await pause(page);
  await lines(page).nth(1).getByRole("button", { name: /^Sửa/ }).click();
  await button(page, /^M 40.000đ/).click();
  await page.getByRole("textbox", { name: "Số lượng" }).fill("3");
  await button(page, "Lưu").click();
  await expect(total(page)).toHaveText("164.000đ");
  await expect(lines(page).nth(1)).toContainText("135.000đ");
  await expect(lines(page).nth(1)).toContainText("ít đá");
  await expect(reason(page)).toHaveText("Bản app này chưa thu tiền được");

  await pause(page);
  await button(page, "Lưu chờ").click();
  await page.keyboard.type("bàn 5");
  await page.keyboard.press("Enter");
  await expect(page.getByText("Bấm món để thêm vào đơn")).toBeVisible();
  await expect(total(page)).toHaveText("");

  await page.reload();
  await button(page, "Đã lưu (1)").click();
  await button(page, /^Lấy lại đơn.*bàn 5/).click();
  await expect(total(page)).toHaveText("164.000đ");

  await page.reload();
  await expect(lines(page)).toHaveCount(2);
  await expect(total(page)).toHaveText("164.000đ");

  // Máy khác đổi giá và báo hết hàng: đơn đang mở thấy ngay mà không ai bấm gì.
  const [coffee, tea] = made;
  if (!coffee || !tea) throw new Error("thiếu món");
  const headers = { Authorization: `Bearer ${await tokenOf(page)}`, "Content-Type": "application/json" };
  const send = (method: string, path: string, body: object) =>
    fetch(sharedServer().url + path, { method, headers, body: JSON.stringify(body) }).then((r) => r.status);
  const { id: coffeeId, sold_out: _, ...rest } = coffee;
  const variants = rest.variants.map((v) => ({ ...v, price: 32_000 }));
  expect(await send("PUT", `/v1/products/${coffeeId}`, { ...rest, variants })).toBe(200);
  await expect(total(page)).toHaveText("167.000đ");
  await expect(lines(page).nth(0)).toContainText("Giá vừa đổi, trước là 29.000đ");
  expect(await send("PATCH", `/v1/products/${tea.id}/availability`, { sold_out: true })).toBe(200);
  await expect(lines(page).nth(1)).toContainText(/hết hàng/i);
  await expect(reason(page)).toHaveText("Có món không bán được");
  await expect(lines(page)).toHaveCount(2);
});

test("tên dài, giá lớn và nhiều dòng: không tràn, nút thu tiền luôn thấy", async ({ page }) => {
  test.setTimeout(90_000);
  const { tag } = await openSales(page, (t, groups) => [
    { name: `${unbroken.slice(0, 91)} ${t}`, variants: sizesOf(100_000_000) },
    { name: `Dài ${t}`, variants: sizesOf(100_000_000, 90_000_000), modifier_group_ids: groups },
    ...Array.from({ length: 12 }, (_, i) => ({ name: `Món ${i} ${t}` })),
  ]);
  const picture = process.env.E2E_SCREENSHOTS ? `${process.env.E2E_SCREENSHOTS}/ban-hang` : undefined;
  await inspect(page, picture && `${picture}-trong`);
  await button(page, new RegExp(`^${unbroken.slice(0, 91)}`)).click();
  await button(page, new RegExp(`^Dài ${tag}`)).click();
  await inspect(page, picture && `${picture}-chon`);
  await button(page, /^M 100/).click();
  await button(page, "50% đường").click();
  await button(page, /^Ươ/).last().click();
  await page.getByRole("textbox", { name: "Số lượng" }).fill("99");
  await page.getByRole("textbox", { name: "Ghi chú" }).fill(unbroken.repeat(2));
  await button(page, "Thêm vào đơn").click();
  for (let i = 0; i < 12; i++) {
    // oxlint-disable-next-line no-await-in-loop -- Từng thao tác của người dùng.
    await button(page, new RegExp(`^Món ${i} ${tag}`)).click();
  }
  // Dòng vừa thêm nằm trong tầm nhìn, và cuối đơn không bị đẩy đi.
  await expect(lines(page).last()).toBeInViewport({ ratio: 0.9 });
  for (const size of sizes) {
    // oxlint-disable-next-line no-await-in-loop
    await page.setViewportSize(size);
    // oxlint-disable-next-line no-await-in-loop
    await expect(button(page, "Thu tiền (F9)")).toBeInViewport({ ratio: 1 });
  }
  await expect(total(page)).toHaveText(/^19\.\d{3}\.\d{3}\.\d{3}đ$/);
  await inspect(page, picture && `${picture}-don`);
  await button(page, "Lưu chờ").click();
  await inspect(page);
  await page.getByRole("dialog").getByRole("button", { name: "Lưu chờ" }).click();
  await button(page, "Đã lưu (1)").click();
  await inspect(page, picture && `${picture}-luu-cho`);
});

test("chữ gấp đôi: cuộn chuột tới được mọi nút, chữ nằm gọn trong nút", async ({ page }) => {
  test.setTimeout(90_000);
  const { tag } = await openSales(page, (t, groups) => [
    { name: `Cà phê sữa đá ${t}` },
    { name: `Trà đào ${t}`, modifier_group_ids: groups },
  ]);
  await button(page, new RegExp(`^Cà phê sữa đá ${tag}`)).click();
  await doubleText(page);
  await page.setViewportSize(sizes[1]);
  const spilled = () =>
    page.evaluate(() =>
      [...document.querySelectorAll("button")]
        // Số lượng trên ô món cố ý nằm ngoài góc ô.
        .filter((e) => e.offsetParent !== null && !e.querySelector(".absolute"))
        .filter((e) => e.scrollWidth > e.clientWidth || e.scrollHeight > e.clientHeight)
        .map((e) => e.textContent),
    );
  expect(await spilled()).toEqual([]);
  await button(page, new RegExp(`^Trà đào ${tag}`)).click();
  expect(await spilled()).toEqual([]);
  await button(page, "Đóng").click();
  await page.setViewportSize({ width: 512, height: 360 });
  await reachByWheel(page, page.getByRole("main"));
  await button(page, new RegExp(`^Trà đào ${tag}`)).click();
  await reachByWheel(page, page.getByRole("main"));
});

test("200 món: gõ tìm, đổi danh mục, chạm vào món và cuộn đều nhanh", async ({ page, browserName }) => {
  test.setTimeout(90_000);
  const { tag } = await openSales(page, (t) => Array.from({ length: 200 }, (_, i) => ({ name: `Cà phê ${i} ${t}` })));
  const tiles = page.getByRole("group", { name: "Món", exact: true }).getByRole("button");
  await expect(tiles).toHaveCount(200);
  // Giả một máy yếu: CPU chậm đi 6 lần. Chỉ Chromium làm được.
  if (browserName === "chromium") {
    const cdp = await page.context().newCDPSession(page);
    await cdp.send("Emulation.setCPUThrottlingRate", { rate: 6 });
  }
  const measured = await page.evaluate(async (name) => {
    const painted = () => new Promise((next) => requestAnimationFrame(() => setTimeout(next)));
    const time = async (act: () => void) => {
      const start = performance.now();
      act();
      await painted();
      return performance.now() - start;
    };
    const find = <T extends Element>(selector: string, text = "") => {
      const found = [...document.querySelectorAll<T>(selector)].find((e) => e.textContent.startsWith(text));
      if (!found) throw new Error(`${selector} ${text}`);
      return found;
    };
    const input = find<HTMLInputElement>("[role=searchbox]");
    const type = (text: string) => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")?.set?.call(input, text);
      input.dispatchEvent(new Event("input", { bubbles: true }));
    };
    const out: Record<string, number[]> = { "gõ tìm": [], "đổi danh mục": [], "chạm món": [] };
    for (const text of ["c", "ca", "cap", "", "1", "12", "", "cp", "cp1", ""]) {
      out["gõ tìm"]?.push(await time(() => type(text)));
    }
    for (let i = 0; i < 10; i++) {
      const chip = find<HTMLElement>("[aria-pressed]", i % 2 === 0 ? `Món ${name}` : "Tất cả");
      out["đổi danh mục"]?.push(await time(() => chip.click()));
    }
    for (let i = 0; i < 10; i++) {
      const tile = find<HTMLElement>("[aria-label='Món'] button", `Cà phê ${i * 7} ${name}`);
      out["chạm món"]?.push(await time(() => tile.click()));
    }
    const area = find<HTMLElement>("[aria-label='Món']").parentElement;
    if (!area) throw new Error("không có vùng cuộn");
    const scroll = async (box: Element) => {
      const frames: number[] = [];
      let last = await new Promise<number>((next) => requestAnimationFrame(next));
      for (let i = 0; i < 60; i++) {
        box.scrollBy(0, 60);
        const now = await new Promise<number>((next) => requestAnimationFrame(next));
        frames.push(now - last);
        last = now;
      }
      return frames;
    };
    out.cuộn = await scroll(area);
    // Cùng chỗ đó nhưng chỉ có nền trơn: phần chậm của riêng máy.
    const { scrollHeight } = area;
    const plain = document.createElement("div");
    plain.style.height = `${scrollHeight}px`;
    area.replaceChildren(plain);
    out["cuộn nền trơn"] = await scroll(area);
    return out;
  }, tag);
  const medians = Object.fromEntries(
    Object.entries(measured).map(([what, times]) => {
      const sorted = times.toSorted((a, b) => a - b);
      return [what, Math.round(sorted[Math.floor(sorted.length / 2)] ?? 0)];
    }),
  );
  const numbers = JSON.stringify(medians);
  test.info().annotations.push({ type: "trung vị, ms", description: numbers });
  // Hiện trong log của CI, để thấy khi nó chậm dần.
  // oxlint-disable-next-line no-console
  console.log(browserName, numbers);
  for (const what of ["gõ tìm", "đổi danh mục", "chạm món"]) expect(medians[what], what).toBeLessThan(200);
  // 200 món không được làm cuộn chậm thêm quá một khung hình. WebKit trên CI vẽ không có GPU, mất thêm 14 đến 31 ms tùy
  // lần chạy, nên ở đó chỉ ghi số ra log.
  if (browserName === "chromium")
    expect((medians.cuộn ?? 0) - (medians["cuộn nền trơn"] ?? 0), numbers).toBeLessThanOrEqual(17);
  await expect(lines(page)).toHaveCount(10);
});
