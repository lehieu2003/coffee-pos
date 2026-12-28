import { expect, type Page, test } from "@playwright/test";
import { doubleText, inspect, newManager, signedIn, signIn } from "./app";
import { password, sharedServer } from "./server";

const sql = (query: string) => sharedServer().sql(query);

const expireSessions = (username: string) =>
  sql(`DELETE FROM sessions USING users WHERE sessions.user_id = users.id AND users.username = '${username}'`);

/** Gọi API từ trang, đúng đường mà platform/api.ts dùng. */
const request = (page: Page, path: string) =>
  page.evaluate(async (target) => {
    const state = await (window as unknown as { mygo: { call(name: string): Promise<{ visit: number }> } }).mygo.call(
      "Session.State",
    );
    const response = await fetch(`pos://localhost${target}`, { headers: { "X-Pos-Visit": String(state.visit) } });
    return { status: response.status, headers: [...response.headers], body: await response.text() };
  }, path);

test("đăng nhập chỉ bằng bàn phím, và trang không bao giờ thấy token", async ({ page }) => {
  const problems: string[] = [];
  page.on("console", (m) => m.type() === "error" && problems.push(m.text()));
  page.on("pageerror", (e) => problems.push(e.message));
  const answers: Promise<string>[] = [];
  page.on("response", (r) => {
    if (r.url().includes("/webhost/call")) answers.push(r.text().catch(() => ""));
  });

  const username = await newManager("Lan Nguyễn");
  await page.goto("/");
  await expect(page.getByLabel("Tên đăng nhập")).toBeFocused();
  await inspect(page);
  await page.keyboard.type(username);
  await page.keyboard.press("Enter");
  await page.keyboard.type(password);
  await page.keyboard.press("Enter");
  await signedIn(page);
  await expect(page.getByText("Lan Nguyễn")).toBeVisible();
  await expect(page.getByText("Quản lý")).toBeVisible();
  await expect(page.getByText("Đã kết nối")).toBeVisible();
  await inspect(page);

  // Server chỉ giữ mã băm của token, nên so mã băm của mọi chuỗi giống token mà trang đã nhận.
  // Đọc /v1/me vì test khác không làm nó dài ra: câu trả lời dài hơn 2 KB được gửi từng phần, với header khác.
  const me = await request(page, "/v1/me");
  expect(me.status).toBe(200);
  expect(me.headers.map(([name]) => name).sort()).toEqual([
    "cache-control",
    "content-length",
    "content-type",
    "date",
    "x-content-type-options",
  ]);
  const seen = [me.body, ...(await Promise.all(answers)), await page.content()].join("\n");
  const hashes = await sql("SELECT encode(token_hash, 'hex') FROM sessions");
  const words = [...new Set(seen.match(/[A-Za-z0-9_-]{20,}/g))];
  const hashed = await page.evaluate(async (list) => {
    const hex = (b: ArrayBuffer) => [...new Uint8Array(b)].map((x) => x.toString(16).padStart(2, "0")).join("");
    return Promise.all(list.map(async (w) => hex(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(w)))));
  }, words);
  expect(hashed.filter((h) => hashes.includes(h))).toEqual([]);
  expect(problems).toEqual([]);
});

test("sai mật khẩu, rồi bị khóa tạm vì sai nhiều lần", async ({ page }) => {
  const username = await newManager();
  await page.goto("/");
  await signIn(page, username, "sai-mat-khau");
  await expect(page.getByRole("alert")).toHaveText("Tên đăng nhập hoặc mật khẩu không đúng");
  await expect(page.getByLabel("Mật khẩu", { exact: true })).toBeFocused();
  await inspect(page);
  await expect(async () => {
    await signIn(page, username, "sai-mat-khau");
    await expect(page.getByRole("alert")).toContainText("quá nhiều lần", { timeout: 1000 });
  }).toPass();
  await inspect(page);
});

test("mở lại app thì vẫn đăng nhập, đăng xuất rồi thì không", async ({ page }) => {
  const username = await newManager();
  await page.goto("/");
  await signIn(page, username);
  await signedIn(page);
  await page.request.post("/webhost/restart");
  await page.reload();
  await signedIn(page);

  await page.getByRole("button", { name: "Đăng xuất" }).click();
  await expect(page.getByLabel("Tên đăng nhập")).toBeVisible();
  const left = () =>
    sql(`SELECT count(*) FROM sessions JOIN users ON users.id = user_id WHERE username = '${username}'`);
  await expect.poll(left).toBe("0");
  await page.request.post("/webhost/restart");
  await page.reload();
  await expect(page.getByLabel("Tên đăng nhập")).toBeVisible();
});

test("hết phiên thì đăng nhập lại ngay trên màn đang dở", async ({ page }) => {
  const username = await newManager();
  const other = await newManager("Minh");
  await page.goto("/");
  await signIn(page, username);
  await signedIn(page);

  await expireSessions(username);
  expect((await request(page, "/v1/menu")).status).toBe(401);
  const dialog = page.getByRole("dialog", { name: "Phiên đăng nhập đã hết hạn" });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByLabel("Tên đăng nhập")).toHaveValue(username);
  await expect(dialog.getByLabel("Mật khẩu", { exact: true })).toBeFocused();
  await inspect(page);
  await page.keyboard.press("Escape");
  // Tab không ra khỏi hộp.
  for (let i = 0; i < 8; i++) {
    await page.keyboard.press("Tab");
    expect(await dialog.evaluate((d) => d.contains(document.activeElement))).toBe(true);
  }
  await dialog.getByLabel("Mật khẩu", { exact: true }).fill(password);
  await page.keyboard.press("Enter");
  await expect(dialog).toBeHidden();
  expect((await request(page, "/v1/menu")).status).toBe(200);

  await expireSessions(username);
  expect((await request(page, "/v1/menu")).status).toBe(401);
  await signIn(page, other);
  await expect(page.getByText("Minh")).toBeVisible();
});

test("đổi máy chủ và mất kết nối", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Máy chủ" }).click();
  const address = page.getByLabel("Địa chỉ máy chủ");
  await address.fill("http://pos.example.com");
  await page.keyboard.press("Enter");
  await expect(page.getByText("Địa chỉ máy chủ phải bắt đầu bằng https://")).toBeVisible();
  await inspect(page);
  // Không có gì nghe ở cổng 9.
  await address.fill("http://127.0.0.1:9");
  await page.keyboard.press("Enter");
  await expect(page.getByText("Mất kết nối")).toBeVisible();
  await inspect(page);
  await signIn(page, "lan");
  await expect(page.getByRole("alert")).toContainText("Không kết nối được máy chủ");
  await expect(page.getByLabel("Mật khẩu", { exact: true })).toHaveValue(password);
});

test("tên dài không vỡ bố cục, và chữ số cùng độ rộng", async ({ page }) => {
  const long = "Nguyễn Thị ".repeat(9).trim();
  const username = await newManager(long);
  await page.goto("/");
  await signIn(page, username);
  await signedIn(page);
  await inspect(page);
  await expect(page.getByTitle(long)).toBeVisible();
  await expect(page.getByRole("button", { name: "Đăng xuất" })).toBeInViewport({ ratio: 1 });
  const widths = await page.evaluate(() => {
    const measure = (text: string) => {
      const span = document.createElement("span");
      span.className = "digits";
      span.textContent = text;
      document.body.append(span);
      const { width } = span.getBoundingClientRect();
      span.remove();
      return width;
    };
    return ["1111111111", "0000000000", "8888888888"].map(measure);
  });
  expect(new Set(widths).size).toBe(1);
});

test("chữ gấp đôi hoặc phóng to 200%: cuộn chuột tới được mọi nút ở thanh bên", async ({ page }) => {
  const username = await newManager("Nguyễn Thị ".repeat(9).trim());
  await page.goto("/");
  await signIn(page, username);
  await signedIn(page);
  const sidebar = page.getByRole("region", { name: "Tài khoản và kết nối" }).locator("..");
  await expect(sidebar.getByRole("button")).toHaveText([
    "Bán hàng",
    "Ca và két tiền",
    "Menu",
    "Nhân viên",
    "Đăng xuất",
  ]);
  for (const doubled of [false, true]) {
    if (doubled) await doubleText(page);
    for (const size of [
      { width: 1024, height: 720 },
      { width: 512, height: 360 },
    ]) {
      await page.setViewportSize(size);
      await page.mouse.move(100, 100);
      for (const button of await sidebar.getByRole("button").all()) {
        await page.mouse.wheel(0, -5000);
        let tries = 0;
        await expect(
          async () => {
            if (tries++ > 0) await page.mouse.wheel(0, 100);
            await expect(button).toBeInViewport({ ratio: 0.99, timeout: 100 });
          },
          `${await button.innerText()}, ${size.width}×${size.height}, chữ gấp đôi: ${doubled}`,
        ).toPass({ timeout: 5000 });
      }
    }
  }
});

test("vừa đăng nhập thì không có viền quanh cả màn, trừ khi đang đi lại bằng Tab", async ({ page }) => {
  const username = await newManager();
  const main = page.getByRole("main");
  const outline = () => main.evaluate((e) => getComputedStyle(e).outlineStyle);
  await page.goto("/");
  await page.getByLabel("Tên đăng nhập").click();
  await page.keyboard.type(username);
  await page.keyboard.press("Enter");
  await page.keyboard.type(password);
  await page.keyboard.press("Enter");
  await signedIn(page);
  await main.evaluate((e) => e.focus());
  await expect(main).toBeFocused();
  expect(await outline()).toBe("none");
  await page.keyboard.press("Tab");
  await main.evaluate((e) => e.focus());
  expect(await outline()).toBe("solid");
  await page.mouse.click(5, 700);
  await main.evaluate((e) => e.focus());
  expect(await outline()).toBe("none");
});
