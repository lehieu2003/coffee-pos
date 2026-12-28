import { readdirSync, readFileSync } from "node:fs";
import { describe, expect, test } from "vitest";
import { screens } from "@/app/screens";

const css = readFileSync("src/styles.css", "utf8");

/** Biến màu của chế độ sáng, tối, và của cài đặt tương phản cao. */
function palettes(): Record<string, Record<string, string>> {
  const read = (block: string) =>
    Object.fromEntries([...block.matchAll(/--color-([\w-]+):\s*(#[0-9a-f]{6});/g)].map((m) => [m[1], m[2]]));
  const block = (start: string) => {
    const from = css.indexOf(start);
    if (from < 0) throw new Error(`styles.css không có ${start}`);
    return css.slice(from, css.indexOf("\n}\n", from));
  };
  const light = read(block("@theme static {"));
  const dark = { ...light, ...read(block("@media (prefers-color-scheme: dark) {")) };
  return {
    sáng: light,
    tối: dark,
    "sáng, tương phản cao": { ...light, ...read(block("@media (prefers-contrast: more) {")) },
    "tối, tương phản cao": {
      ...dark,
      ...read(block("@media (prefers-contrast: more) and (prefers-color-scheme: dark) {")),
    },
  };
}

function luminance(hex: string): number {
  const [r = 0, g = 0, b = 0] = [1, 3, 5].map((i) => {
    const v = Number.parseInt(hex.slice(i, i + 2), 16) / 255;
    return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: string, b: string): number {
  const [x, y] = [luminance(a), luminance(b)];
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

// [chữ, nền] cần 4.5:1; hình cần 3:1. Thêm màu hoặc cách phối mới thì thêm cặp vào đây.
const text = [
  ["on-accent", "accent"],
  ["on-accent", "accent-hover"],
  ["on-accent", "accent-pressed"],
  ["on-danger", "danger"],
  ["on-danger", "danger-hover"],
  ["on-danger", "danger-pressed"],
  ["success", "success-tint"],
  ["warning", "warning-tint"],
  ["danger", "danger-tint"],
  ["accent", "accent-tint"],
  ["accent", "surface-hover"],
  ["accent", "surface-pressed"],
  ["ink", "accent-tint"],
  ["muted", "accent-tint"],
  ["on-inverse", "inverse"],
  ...["page", "surface", "surface-hover", "surface-pressed"].flatMap((bg) => [
    ["ink", bg],
    ["muted", bg],
  ]),
  ...["page", "surface"].flatMap((bg) => ["danger", "warning", "success", "accent"].map((fg) => [fg, bg])),
] as [string, string][];
const graphic = [
  ["field", "accent-tint"],
  ["accent", "accent-tint"],
  ["page", "field"],
  ["page", "accent"],
  ["field", "page"],
  ["field", "surface"],
] as [string, string][];

describe("tương phản", () => {
  for (const [mode, colors] of Object.entries(palettes())) {
    test(`${mode}`, () => {
      const weak = (pairs: [string, string][], least: number) =>
        pairs
          .map(([fg, bg]) => ({ pair: `${fg} trên ${bg}`, ratio: contrast(colors[fg] ?? "", colors[bg] ?? "") }))
          .filter(({ ratio }) => !(ratio >= least));
      expect(weak(text, 4.5)).toEqual([]);
      expect(weak(graphic, 3)).toEqual([]);
    });
  }
});

test("màu, cỡ chữ và khoảng cách chỉ lấy từ styles.css", () => {
  const files = readdirSync("src", { recursive: true, encoding: "utf8" }).filter((f) => /(?<!\.test)\.tsx$/.test(f));
  expect(files.length).toBeGreaterThan(10);
  const found = files.flatMap((file) => {
    const source = readFileSync(`src/${file}`, "utf8");
    // Mã màu, giá trị tự đặt trong lớp của Tailwind như p-[13px], và kiểu viết thẳng vào phần tử.
    return [...source.matchAll(/#[0-9a-fA-F]{6}\b|[a-z]-\[[^\]]*\](?!:)|style=\{/g)].map((m) => `${file}: ${m[0]}`);
  });
  expect(found).toEqual([]);
});

test("mỗi màn có tên và chỗ đứng riêng", () => {
  const unique = (values: unknown[]) => expect(new Set(values).size).toBe(values.length);
  unique(screens.map((s) => s.id));
  unique(screens.map((s) => s.order));
  for (const s of screens) expect(readdirSync("src/features")).toContain(s.id);
});
