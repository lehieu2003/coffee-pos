import type { Schemas } from "@/platform/api";
import type { ApiError, ErrorCode } from "@/platform/errors";
import { emptyCart, type FoundOrder, type OwnCart, type Pending } from "./data";

/** Đơn đã trả tiền, đang chờ thu, hoặc không còn để thu vì đã hủy hay không có. */
type OrderState = "paid" | "waiting" | "none";

interface Refusal {
  /**
   * "always": server chỉ trả lỗi này sau khi tra khóa mà không thấy, nên mọi lần gửi **đã xử lý xong** đều chưa ghi. Lần gửi
   * trước còn trên đường thì vẫn có thể được ghi sau; xem `OwnCart.refused`.
   *
   * "first": server có thể trả lỗi này trước khi tra khóa, nên nó chỉ nói về chính lần gửi này. Ở lần gửi lại thì phải giữ
   * khóa, vì lần trước có thể đã ghi.
   */
  when: "always" | "first";
  /** Trạng thái của đơn mà lỗi này cho biết. */
  order?: OrderState;
}

const always: Refusal = { when: "always" };
const first: Refusal = { when: "first" };

// `field` không giúp phân biệt: server kiểm tra nội dung theo hợp đồng trước khi tra khóa và cũng trả `field`.
const common = { invalid_request: first, forbidden: first, payload_too_large: first };

/**
 * Mọi lỗi 4xx cho phép bỏ khóa. Lỗi không có ở đây thì phải giữ khóa: `offline`, mọi 5xx kể cả 503, 401,
 * `session_changed`, `idempotency_conflict`, và mọi mã khác, gồm cả mã mới mà bản app này chưa biết.
 */
const refusals: Record<Pending["operation"], Partial<Record<ErrorCode, Refusal>>> = {
  createOrder: {
    ...common,
    item_unavailable: always,
    total_changed: always,
    shift_required: always,
    transfer_disabled: always,
  },
  payOrder: {
    ...common,
    already_paid: { when: "always", order: "paid" },
    invalid_state: { when: "always", order: "none" },
    shift_required: always,
    transfer_disabled: always,
    // Cũng là mã của đường dẫn không có trên server, nên không coi là đơn đã mất: thu ngân tra cứu rồi `settle`.
    not_found: first,
  },
  cancelOrder: {
    ...common,
    already_paid: { when: "always", order: "paid" },
    invalid_state: { when: "always", order: "none" },
    not_found: first,
  },
};

const maxRefused = 5;

/** Nhớ thêm một khóa, bỏ khóa cũ nhất khi quá nhiều. Khóa đã nhớ thì chuyển về cuối. */
const remember = (refused: Pending[], pending: Pending) =>
  [...refused.filter((p) => p.key !== pending.key), pending].slice(-maxRefused);

const stateOf = (order: FoundOrder): OrderState =>
  order.payment_status === "PAID" ? "paid" : order.status === "CANCELLED" ? "none" : "waiting";

/**
 * Cho biết `order` có thể là đơn của lần gửi này không. Với `createOrder` thì phải đúng tổng đã gửi. Gửi kèm `payment` thì
 * đơn được tạo và trả tiền trong một transaction, và đơn đã trả không bao giờ bị hủy, nên đơn đang chờ hay đã hủy là của lần
 * bán khác. Gửi không kèm `payment` thì trạng thái nào cũng được, vì máy khác có thể đã thu hoặc hủy.
 */
export function canBeFrom(pending: Pending, order: FoundOrder): boolean {
  if (pending.operation !== "createOrder") return order.id === pending.order_id;
  const { expected_total, payment } = JSON.parse(pending.body) as Schemas["OrderInput"];
  return order.total === expected_total && (!payment || stateOf(order) === "paid");
}

/** Giỏ sau khi biết trạng thái của đơn `id`; `id` null là đơn vừa được tạo từ giỏ này. */
function withOrder(cart: OwnCart, id: string | null, state: OrderState, order: FoundOrder | null): OwnCart {
  const rest = { ...cart, pending: null };
  if (id === null) {
    if (state === "paid") return emptyCart;
    return {
      ...rest,
      // Thấy đơn, dù đã hủy, thì phải quên: các khóa này sẽ trả lại đơn cũ. Không thấy thì yêu cầu có thể đến sau.
      refused: order || !cart.pending ? [] : remember(cart.refused, cart.pending),
      order: order && state === "waiting" ? { id: order.id, number: order.number } : null,
    };
  }
  // Đơn thu hoặc hủy từ màn tra cứu không liên quan đến giỏ.
  if (cart.order?.id !== id || state === "waiting") return rest;
  return state === "paid" ? emptyCart : { ...rest, order: null };
}

/**
 * Giỏ sau khi đã thấy đơn trên server, hoặc biết là không có (null). Khóa và giỏ đổi cùng lúc, nên không có lúc nào mất
 * khóa mà món còn chờ thu.
 */
export function afterOrder(cart: OwnCart, id: string | null, order: FoundOrder | null): OwnCart {
  return withOrder(cart, id, order ? stateOf(order) : "none", order);
}

/** Giỏ sau khi `pending` nhận lỗi, hoặc null khi phải giữ khóa. `isFirst` là đây là lần gửi đầu tiên của khóa. */
export function afterError(cart: OwnCart, pending: Pending, err: ApiError, isFirst: boolean): OwnCart | null {
  if (err.status < 400 || err.status >= 500) return null;
  const refusal = refusals[pending.operation][err.code];
  if (!refusal || (refusal.when === "first" && !isFirst)) return null;
  if (refusal.order) return withOrder(cart, pending.order_id, refusal.order, null);
  // Chỉ `createOrder` mới cần nhớ: thu hai lần một đơn thì server tự chặn bằng trạng thái của đơn.
  const late = pending.operation === "createOrder" && !isFirst;
  return { ...cart, pending: null, refused: late ? remember(cart.refused, pending) : cart.refused };
}
