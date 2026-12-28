import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterAll, afterEach, beforeAll, beforeEach } from "vitest";
import { resetCart } from "@/features/sales/cart";
import { resetToasts } from "@/shared/ui/toast";
import { resetSession } from "@/platform/session";
import { resetUnsaved } from "@/platform/unsaved";
import { checkAccessibility } from "./axe";
import { FakeHost } from "./host";
import { server } from "./server";
import { sight } from "./sight";

// jsdom chưa có các hàm này, mà Radix và TanStack Router có gọi.
window.scrollTo = () => {};
Element.prototype.scrollIntoView = () => {};
Element.prototype.hasPointerCapture = () => false;
Element.prototype.setPointerCapture = () => {};
Element.prototype.releasePointerCapture = () => {};
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

sight.install();

beforeAll(() => server.listen({ onUnhandledFrame: "error" }));

beforeEach(() => {
  resetSession();
  resetUnsaved();
  resetToasts();
  resetCart();
  sight.reset();
  new FakeHost().install();
});

afterEach(async () => {
  try {
    await checkAccessibility();
  } finally {
    cleanup();
    server.resetHandlers();
  }
});

afterAll(() => server.close());
