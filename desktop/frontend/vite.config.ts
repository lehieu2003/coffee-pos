import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import type { Plugin } from "vite";
import { defineConfig } from "vitest/config";

// Không có script inline và không có nguồn nào ngoài app. Kiểu inline được phép vì Radix chèn thẻ <style> khi mở hộp
// thoại. Trên Windows, WebView2 phục vụ scheme pos dưới dạng http://pos.localhost.
const policy = [
  "default-src 'none'",
  "script-src 'self'",
  "style-src 'self' 'unsafe-inline'",
  "font-src 'self'",
  "img-src 'self' data: blob:",
  "connect-src 'self' pos: http://pos.localhost",
  "base-uri 'none'",
  "form-action 'none'",
].join("; ");

// Chỉ có trong bản build: lúc phát triển, Vite cần script inline và WebSocket để tải lại nóng.
const contentSecurityPolicy: Plugin = {
  name: "content-security-policy",
  apply: "build",
  transformIndexHtml: () => [
    { tag: "meta", attrs: { "http-equiv": "Content-Security-Policy", content: policy }, injectTo: "head-prepend" },
  ],
};

// `build.license` chỉ thấy gói có mã JavaScript, mà giấy phép OFL đòi đi kèm font.
const fontLicense: Plugin = {
  name: "font-license",
  apply: "build",
  generateBundle() {
    const source = readFileSync(new URL("./node_modules/@fontsource/be-vietnam-pro/LICENSE", import.meta.url));
    this.emitFile({ type: "asset", fileName: "licenses-font.txt", source });
  },
};

export default defineConfig({
  plugins: [react(), tailwindcss(), contentSecurityPolicy, fontLicense],
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  build: {
    // WebKit của macOS 13, là bản cũ nhất mà MyGo hỗ trợ.
    target: "safari16",
    // Giấy phép của mọi gói có trong app đi kèm app.
    license: { fileName: "licenses.md" },
    // Font nằm trong file riêng, vì CSP không cho font dạng data:.
    assetsInlineLimit: 0,
  },
  test: {
    environment: "jsdom",
    include: ["src/**/*.test.{ts,tsx}"],
    setupFiles: ["src/test/setup.ts"],
    restoreMocks: true,
  },
});
