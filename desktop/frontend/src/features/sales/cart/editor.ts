import { emptyCart, type CartItem, type CartLine, type OwnCart } from "./data";
import { CartError } from "./errors";
import { isQuantity, place, putBack, type Lines } from "./lines";
import type { CartStore } from "./store";

const maxHeld = 20;

/** Sửa giỏ và lưu chờ. Việc bị từ chối trả về lỗi và không đổi gì. */
export class CartEditor {
  /** Giỏ của mỗi người trước khi dòng cuối bị bỏ, vì giỏ trống không giữ ghi chú và các khóa bị từ chối. */
  readonly #emptied = new Map<string, OwnCart>();

  constructor(readonly store: CartStore) {}

  /** Đổi món trong giỏ. */
  edit(staff: string, change: (lines: Lines) => CartLine[] | CartError): CartError | null {
    const refused = this.#refuse(staff);
    if (refused) return refused;
    const cart = this.store.cart(staff);
    const lines = change(cart.lines);
    if (lines instanceof CartError) return lines;
    if (lines.length === 0) this.#emptied.set(staff, cart);
    this.store.put(staff, lines.length > 0 ? { ...cart, lines } : emptyCart);
    return null;
  }

  add(staff: string, item: CartItem): CartError | null {
    return this.edit(staff, (lines) => place(lines, item));
  }

  replace(staff: string, id: string, item: CartItem): CartError | null {
    return this.edit(staff, (lines) => place(lines, item, id));
  }

  /** Đưa một dòng vừa bỏ về chỗ cũ. Giỏ đang trống thì có lại cả ghi chú và các khóa bị từ chối. */
  restore(staff: string, line: CartLine, at: number): CartError | null {
    const refused = this.#refuse(staff);
    if (refused) return refused;
    const cart = this.store.cart(staff);
    const lines = putBack(cart.lines, line, at);
    if (lines instanceof CartError) return lines;
    const base = cart.lines.length === 0 ? (this.#emptied.get(staff) ?? cart) : cart;
    this.store.put(staff, { ...base, lines });
    return null;
  }

  setQuantity(staff: string, id: string, quantity: number): CartError | null {
    return this.edit(staff, (lines) => {
      if (!lines.some((l) => l.id === id)) return new CartError("line_gone");
      if (!isQuantity(quantity)) return new CartError("quantity");
      return lines.map((l) => (l.id === id ? { ...l, quantity } : l));
    });
  }

  hold(staff: string, note: string): CartError | null {
    const refused = this.#refuse(staff);
    if (refused) return refused;
    const { lines } = this.store.cart(staff);
    const { held } = this.store.snapshot().file;
    if (lines.length === 0) return new CartError("empty");
    if (held.length >= maxHeld) return new CartError("held_full");
    this.store.put(staff, emptyCart, [...held, newHeld(lines, note)]);
    return null;
  }

  resume(staff: string, id: string): CartError | null {
    const refused = this.#refuse(staff);
    if (refused) return refused;
    const { held } = this.store.snapshot().file;
    const wanted = held.find((h) => h.id === id);
    if (!wanted) return new CartError("held_gone");
    const cart = this.store.cart(staff);
    const rest = held.filter((h) => h !== wanted);
    if (cart.lines.length > 0) rest.push(newHeld(cart.lines, cart.note));
    this.store.put(staff, { ...emptyCart, lines: wanted.lines, note: wanted.note }, rest);
    return null;
  }

  dropHeld(id: string): CartError | null {
    if (this.store.snapshot().status !== "ready") return new CartError("not_ready");
    this.store.putHeld(this.store.snapshot().file.held.filter((h) => h.id !== id));
    return null;
  }

  #refuse(staff: string): CartError | null {
    if (this.store.snapshot().status !== "ready") return new CartError("not_ready");
    const { pending, order } = this.store.cart(staff);
    if (pending) return new CartError("pending");
    return order ? new CartError("order") : null;
  }
}

function newHeld(lines: Lines, note: string) {
  return { id: crypto.randomUUID(), at: new Date().toISOString(), note: note.trim(), lines: [...lines] };
}
