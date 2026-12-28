import { ApiError, type Schemas } from "@/lib/api";
import { getSession, subscribeSession } from "@/lib/session";
import type { FoundOrder, OwnCart, Pending, SaleRequest } from "./data";
import { CartError } from "./errors";
import { orderInput } from "./lines";
import { afterError, afterOrder } from "./outcome";
import { isExpired, post } from "./request";
import type { CartStore } from "./store";

/** Ghi khóa, gửi, và bỏ khóa của các việc ghi về đơn. */
export class CartSale {
  /** Lần ghi khóa mới nhất xuống đĩa. */
  #recording: Promise<void> = Promise.resolve();
  /** Khóa vừa tạo và chưa gửi lần nào. Chỉ ở trong bộ nhớ: mở lại app thì coi như đã gửi. */
  #unsent: string | null = null;
  #sending: { key: string; visit: number; promise: Promise<Schemas["Order"]> } | null = null;

  constructor(readonly store: CartStore) {}

  async begin(staff: string, request: SaleRequest): Promise<string> {
    if (this.store.snapshot().status !== "ready") throw new CartError("not_ready");
    const cart = this.store.cart(staff);
    const { operation } = request;
    const order_id = request.operation === "createOrder" ? null : request.order_id;
    const body = JSON.stringify(request.body);
    if (cart.pending) {
      const { pending } = cart;
      if (pending.operation !== operation || pending.order_id !== order_id || pending.body !== body) {
        throw new CartError("pending");
      }
      await this.#recording;
      return pending.key;
    }
    if (request.operation === "createOrder") {
      if (cart.order) throw new CartError("order");
      if (cart.lines.length === 0) throw new CartError("empty");
      // Thu xong thì giỏ bị xóa, nên những gì được thu phải đúng là những gì trong giỏ.
      if (JSON.stringify(request.body.lines) !== JSON.stringify(orderInput(cart.lines, 0).lines)) {
        throw new CartError("changed");
      }
    }

    const { refused } = cart;
    const reused = operation === "createOrder" && refused?.body === body && !isExpired(refused) ? refused : null;
    const pending = reused ?? { key: crypto.randomUUID(), operation, order_id, body, at: new Date().toISOString() };
    // Khóa bị từ chối vẫn được nhớ đến khi bán xong, tra cứu xong hoặc giỏ trống; xem outcome.ts và editor.ts. Nhớ lâu hơn
    // thì đơn của khách sau có thể nhận lại đơn của khách này.
    this.store.show(staff, { ...cart, pending });
    this.#unsent = reused ? null : pending.key;
    this.#recording = this.store.write().catch(() => {
      this.#recording = Promise.resolve();
      this.store.put(staff, { ...this.store.cart(staff), pending: null });
      throw new CartError("save_failed");
    });
    await this.#recording;
    return pending.key;
  }

  send(staff: string): Promise<Schemas["Order"]> {
    const { pending } = this.store.cart(staff);
    if (!pending) return Promise.reject(new CartError("nothing_pending"));
    if (this.#sending && this.#isSending(pending)) return this.#sending.promise;
    const promise = this.#send(staff, pending).finally(() => {
      if (this.#sending?.promise === promise) this.#sending = null;
    });
    this.#sending = { key: pending.key, visit: getSession().visit, promise };
    return promise;
  }

  settle(staff: string, found: FoundOrder | null): CartError | null {
    if (this.store.snapshot().status !== "ready") return new CartError("not_ready");
    const cart = this.store.cart(staff);
    const { pending, order } = cart;
    if (!pending && !order) return null;
    if (pending && this.#isSending(pending)) return new CartError("sending");
    const id = pending ? pending.order_id : (order?.id ?? null);
    if (found && !(id === null ? found.total === totalOf(pending) : found.id === id))
      return new CartError("wrong_order");
    this.store.put(staff, afterOrder(cart, id, found));
    return null;
  }

  // Lần gửi của lượt dùng trước không bao giờ trả lời, xem `ready` trong api.ts, nên không tính.
  #isSending(pending: Pending): boolean {
    return this.#sending?.key === pending.key && this.#sending.visit === getSession().visit;
  }

  async #send(staff: string, pending: Pending): Promise<Schemas["Order"]> {
    await this.#recording;
    // Server tính khóa theo nhân viên, nên gửi bằng tài khoản khác là tạo thêm một đơn. Từ đây đến lúc `api` ghi lại lượt
    // dùng không có await nào, nên người dùng không đổi được ở giữa.
    const session = getSession();
    if (session.staff?.id !== staff || session.server_url !== this.store.server) throw new CartError("wrong_staff");
    if (isExpired(pending)) throw new CartError("expired");
    const first = this.#unsent === pending.key;
    this.#unsent = null;

    // Yêu cầu có thể nằm chờ đăng nhập lại nhiều ngày. Đăng ký trước `api`, nên nó bị bỏ trước khi kịp được gửi lại.
    const waiting = new AbortController();
    const unsubscribe = subscribeSession(() => {
      if (isExpired(pending)) waiting.abort(new CartError("expired"));
    });
    try {
      const order = await post(pending, waiting.signal);
      this.#finish(staff, pending, (cart) => afterOrder(cart, pending.order_id, order));
      return order;
    } catch (err) {
      if (err instanceof ApiError) this.#finish(staff, pending, (cart) => afterError(cart, pending, err, first));
      throw err;
    } finally {
      unsubscribe();
    }
  }

  /** Bỏ khóa theo `next`; null là giữ. Chỉ khi khóa đó còn là khóa hiện tại, vì trả lời có thể đến muộn. */
  #finish(staff: string, pending: Pending, next: (cart: OwnCart) => OwnCart | null): void {
    const cart = this.store.cart(staff);
    const after = cart.pending?.key === pending.key ? next(cart) : null;
    if (after) this.store.put(staff, after);
  }
}

/** Tổng mà thu ngân đã thấy khi gửi `createOrder`; server chỉ tạo đơn có đúng tổng này. */
const totalOf = (pending: Pending | null): unknown => pending && JSON.parse(pending.body).expected_total;
