import { act, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, vi } from "vitest";
import { FakeHost } from "./host";
import type { Shop } from "./shop";

/** Phần chung của test mọi màn có danh sách. */

export const staleText = "Chưa tải lại được danh sách. Thông tin có thể đã cũ.";

export const missing = (...texts: (string | RegExp)[]) => {
  for (const text of texts) expect(screen.queryByText(text)).not.toBeInTheDocument();
};

/** Để các kết quả đang trên đường về kịp hiện ra. */
export const settle = () => act(() => vi.advanceTimersByTimeAsync(50));

/** Mất mạng rồi có lại: mọi danh sách đang mở được đọc lại. */
export function reconnect(): void {
  act(() => void FakeHost.current.set({ online: false }));
  act(() => void FakeHost.current.set({ online: true }));
}

/** Tua qua ba nhịp tự tải lại. */
export const wait = () => act(() => vi.advanceTimersByTimeAsync(15_000));

/** Chờ `op` được gọi đủ `n` lần, và chỉ `n` lần. */
export async function calls<B>(shop: Shop, op: string, n: number): Promise<B[]> {
  await waitFor(() => expect(shop.of(op).length).toBeGreaterThanOrEqual(n));
  await settle();
  expect(shop.of(op)).toHaveLength(n);
  return shop.of(op).map((call) => call.body as B);
}

/** Đồng hồ giả của một file test: chạy như thật, và tua được để thử việc tự tải lại. */
export function fakeClock(): void {
  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
  });
  afterEach(() => {
    vi.useRealTimers();
  });
}
