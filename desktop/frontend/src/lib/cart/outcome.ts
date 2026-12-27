import { ApiError, type Schemas } from "@/lib/api";
import { emptyCart, type OwnCart, type Pending } from "./data";

/** Điều đã biết chắc về đơn của một việc ghi. */
export type Fact = "paid" | "cancelled" | "waiting" | "nothing";

/** Giỏ sau khi `pending` đã có kết quả. Khóa và giỏ đổi cùng lúc, nên không có lúc nào mất khóa mà món còn chờ thu. */
export function resolve(cart: OwnCart, pending: Pending, fact: Fact, order?: Schemas["Order"]): OwnCart {
  const rest = { ...cart, pending: null };
  if (fact === "nothing") return rest;
  if (pending.operation === "createOrder") {
    return fact === "waiting" && order ? { ...rest, order: { id: order.id, number: order.number } } : emptyCart;
  }
  // Đơn thu hoặc hủy từ màn tra cứu không liên quan đến giỏ.
  if (cart.order?.id !== pending.order_id) return rest;
  return fact === "paid" ? emptyCart : { ...rest, order: null };
}

/** Đơn đã được trả hoặc đã hủy từ trước, do máy khác hoặc khóa khác. */
export function factOf(err: unknown): Fact {
  if (!(err instanceof ApiError)) return "nothing";
  if (err.code === "already_paid") return "paid";
  return err.code === "invalid_state" || err.code === "not_found" ? "cancelled" : "nothing";
}
