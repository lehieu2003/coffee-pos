import { act, renderHook, waitFor } from "@testing-library/react";
import { expect } from "vitest";
import type { Schemas } from "@/lib/api";
import { startSession } from "@/lib/session";
import { FakeHost, staff } from "@/test/host";
import { resetCart, useCart, type Cart, type CartItem } from ".";

export const lan = staff("lan", ["orders.sell"]);
export const hoa = staff("hoa", ["orders.sell"]);

export function item(patch: Partial<CartItem> = {}): CartItem {
  return {
    product_id: "p-suada",
    product_name: "Cà phê sữa đá",
    variant_id: "v-m",
    variant_name: "M",
    modifiers: [
      { id: "m-itda", name: "Ít đá" },
      { id: "m-shot", name: "Thêm shot" },
    ],
    quantity: 1,
    note: "",
    ...patch,
  };
}

export const paid = (id = "o1") => ({ id, number: "042", status: "PAID", payment_status: "PAID", total: 35000 });
export const waiting = (id = "o1") => ({ ...paid(id), status: "PENDING_PAYMENT", payment_status: "UNPAID" });
export const cancelled = (id = "o1") => ({ ...waiting(id), status: "CANCELLED" });

export const cash: Schemas["PaymentInput"] = { method: "cash", tendered: 50000 };

/** Mở app với một người đang đăng nhập, và chờ giỏ đọc xong. */
export async function open(person = lan) {
  const host = FakeHost.current;
  if (host.state.staff?.id !== person.id) host.signIn(person);
  await startSession();
  const view = renderHook(() => useCart());
  await waitFor(() => expect(view.result.current.status).not.toBe("loading"));
  /** Làm một việc với giỏ mới nhất, rồi chờ mọi lần ghi xong. */
  const run = async <T>(work: (cart: Cart) => T | Promise<T>): Promise<T> => {
    let value: T | undefined;
    await act(async () => {
      value = await work(view.result.current);
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    return value as T;
  };
  return { host, run, cart: () => view.result.current, unmount: view.unmount };
}

/** Tắt rồi mở lại app: chỉ còn những gì đã nằm trên đĩa. */
export async function restart(app: { unmount: () => void }, person = lan) {
  app.unmount();
  resetCart();
  return open(person);
}

/** Lấy lỗi của một việc phải bị từ chối. */
export const failureOf = (work: Promise<unknown>): Promise<unknown> =>
  work.then(
    () => {
      throw new Error("việc này phải bị từ chối");
    },
    (err: unknown) => err,
  );
