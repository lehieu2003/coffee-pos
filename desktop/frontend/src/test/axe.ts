import axe from "axe-core";
import { expect } from "vitest";

/** Chạy axe trên những gì đang hiện. Tương phản đo ở design.test.ts và ở Playwright, vì jsdom không vẽ. */
export async function checkAccessibility(): Promise<void> {
  if (document.body.childElementCount === 0) return;
  const { violations } = await axe.run(document.body, {
    rules: { "color-contrast": { enabled: false }, region: { enabled: false } },
  });
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.html).join(" | ")}`)).toEqual([]);
}
