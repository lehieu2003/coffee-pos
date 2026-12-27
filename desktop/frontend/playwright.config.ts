import { defineConfig, devices } from "@playwright/test";

// Chạy giao diện đã build với server thật trong Docker, qua desktop/internal/webhost. Dùng: make e2e-frontend
export default defineConfig({
  testDir: "e2e",
  globalSetup: "./e2e/stack.ts",
  fullyParallel: true,
  // Server chỉ xử lý hai lần đăng nhập cùng lúc từ một IP.
  workers: 2,
  forbidOnly: Boolean(process.env.CI),
  timeout: 30_000,
  reporter: process.env.CI ? [["list"], ["github"]] : "list",
  use: {
    baseURL: process.env.WEBHOST_URL,
    locale: "vi-VN",
    timezoneId: "Asia/Ho_Chi_Minh",
    viewport: { width: 1280, height: 800 },
    screenshot: "only-on-failure",
    trace: "retain-on-failure",
  },
  // Cùng họ với webview của app: WebView2 trên Windows và WKWebView trên macOS.
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"], viewport: { width: 1280, height: 800 } } },
    { name: "webkit", use: { ...devices["Desktop Safari"], viewport: { width: 1280, height: 800 } } },
  ],
});
