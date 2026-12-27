import { Files } from "@/generated/mygo";
import { ApiError, type Schemas } from "@/lib/api";
import { getSession, subscribeSession } from "@/lib/session";
import {
  CartError,
  emptyCart,
  emptyFile,
  type CartFile,
  type CartItem,
  type CartLine,
  type OwnCart,
  type Pending,
  type SaleRequest,
} from "./data";
import { fileName, isQuantity, parseFile } from "./file";
import { isExpired, isRefused, post } from "./request";

const maxLines = 50;
const maxHeld = 20;

export interface Snapshot {
  status: "loading" | "ready" | "failed";
  damaged: boolean;
  unsaved: boolean;
  file: CartFile;
}

/** Điều đã biết chắc về đơn của một việc ghi. */
type Fact = "paid" | "cancelled" | "waiting" | "nothing";

type Lines = readonly CartLine[];

/** Ghi chú ở dạng server lưu, để cùng một ghi chú gõ bằng hai bộ gõ không thành hai dòng. */
const clean = (item: CartItem): CartItem => ({ ...item, note: item.note.normalize("NFC").trim() });

const contentOf = (item: CartItem) =>
  JSON.stringify([item.variant_id, item.modifiers.map((m) => m.id).toSorted(), item.note]);

export function orderInput(lines: Lines, expected_total: number): Schemas["OrderInput"] {
  return {
    lines: lines.map(({ variant_id, modifiers, quantity, note }) => ({
      variant_id,
      modifier_ids: modifiers.map((m) => m.id),
      quantity,
      note,
    })),
    expected_total,
  };
}

/** Đặt `item` vào dòng `id`, hoặc vào cuối khi không có dòng đó; giống một dòng khác thì gộp vào dòng ấy. */
function place(lines: Lines, item: CartItem, id?: string): CartLine[] | CartError {
  const cleaned = clean(item);
  const same = lines.find((l) => l.id !== id && contentOf(l) === contentOf(cleaned));
  const quantity = cleaned.quantity + (same?.quantity ?? 0);
  if (!isQuantity(cleaned.quantity) || !isQuantity(quantity)) return new CartError("quantity");
  if (same) return lines.filter((l) => l.id !== id).map((l) => (l === same ? { ...l, quantity } : l));
  if (id !== undefined) return lines.map((l) => (l.id === id ? { ...cleaned, id } : l));
  if (lines.length >= maxLines) return new CartError("too_many_lines");
  return [...lines, { ...cleaned, id: crypto.randomUUID() }];
}

/** Giỏ sau khi `pending` đã có kết quả. Khóa và giỏ đổi cùng lúc, nên không có lúc nào mất khóa mà món còn chờ thu. */
function resolve(cart: OwnCart, pending: Pending, fact: Fact, order?: Schemas["Order"]): OwnCart {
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
function factOf(err: unknown): Fact {
  if (!(err instanceof ApiError)) return "nothing";
  if (err.code === "already_paid") return "paid";
  return err.code === "invalid_state" || err.code === "not_found" ? "cancelled" : "nothing";
}

const isEmpty = (cart: OwnCart) => cart.lines.length === 0 && !cart.note && !cart.order && !cart.pending;

/**
 * Giỏ và khóa của mọi nhân viên trên máy này với một máy chủ. Tất cả nằm trong một file, vì mỗi lần `Files.save` thay
 * trọn một file: cất giỏ, lấy giỏ, hay bỏ khóa cùng giỏ đều xong cả hoặc chưa làm gì.
 */
export class CartStore {
  readonly #name: string;
  readonly #listeners = new Set<() => void>();
  #snapshot: Snapshot = { status: "loading", damaged: false, unsaved: false, file: emptyFile };
  #opened = false;

  // Các lần ghi xếp hàng. Lần ghi nào cũng ghi bản mới nhất, nên lần đã được ghi kèm thì bỏ qua.
  #tail: Promise<unknown> = Promise.resolve();
  #wanted = 0;
  #saved = 0;

  /** Lần ghi khóa mới nhất xuống đĩa. */
  #recording: Promise<void> = Promise.resolve();
  /** Khóa vừa tạo và chưa gửi lần nào. Chỉ ở trong bộ nhớ: mở lại app thì coi như đã gửi. */
  #unsent: string | null = null;
  #sending: { key: string; visit: number; promise: Promise<Schemas["Order"]> } | null = null;

  constructor(readonly server: string) {
    this.#name = fileName(server);
  }

  subscribe = (listener: () => void): (() => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  snapshot = (): Snapshot => this.#snapshot;

  /** Đọc file ở lần gọi đầu tiên. */
  open(): void {
    if (this.#opened) return;
    this.#opened = true;
    void this.#load();
  }

  retry(): void {
    if (this.#snapshot.status === "failed") void this.#load();
    else if (this.#snapshot.unsaved) this.#save();
  }

  cart(staff: string): OwnCart {
    return this.#snapshot.file.carts[staff] ?? emptyCart;
  }

  /** Đổi món trong giỏ. */
  edit(staff: string, change: (lines: Lines) => CartLine[] | CartError): CartError | null {
    const refused = this.#refuse(staff);
    if (refused) return refused;
    const cart = this.cart(staff);
    const lines = change(cart.lines);
    if (lines instanceof CartError) return lines;
    this.#put(staff, { ...cart, lines, note: lines.length > 0 ? cart.note : "" });
    return null;
  }

  add(staff: string, item: CartItem): CartError | null {
    return this.edit(staff, (lines) => place(lines, item));
  }

  replace(staff: string, id: string, item: CartItem): CartError | null {
    return this.edit(staff, (lines) => (lines.some((l) => l.id === id) ? place(lines, item, id) : [...lines]));
  }

  setQuantity(staff: string, id: string, quantity: number): CartError | null {
    return this.edit(staff, (lines) =>
      isQuantity(quantity) ? lines.map((l) => (l.id === id ? { ...l, quantity } : l)) : new CartError("quantity"),
    );
  }

  hold(staff: string, note: string): CartError | null {
    const refused = this.#refuse(staff);
    if (refused) return refused;
    const { lines } = this.cart(staff);
    const { held } = this.#snapshot.file;
    if (lines.length === 0) return new CartError("empty");
    if (held.length >= maxHeld) return new CartError("held_full");
    this.#put(staff, emptyCart, [...held, newHeld(lines, note)]);
    return null;
  }

  resume(staff: string, id: string): CartError | null {
    const refused = this.#refuse(staff);
    if (refused) return refused;
    const { held } = this.#snapshot.file;
    const wanted = held.find((h) => h.id === id);
    if (!wanted) return new CartError("held_gone");
    const cart = this.cart(staff);
    const rest = held.filter((h) => h !== wanted);
    if (cart.lines.length > 0) rest.push(newHeld(cart.lines, cart.note));
    this.#put(staff, { ...emptyCart, lines: wanted.lines, note: wanted.note }, rest);
    return null;
  }

  dropHeld(id: string): CartError | null {
    if (this.#snapshot.status !== "ready") return new CartError("not_ready");
    const { file } = this.#snapshot;
    this.#change({ ...file, held: file.held.filter((h) => h.id !== id) });
    return null;
  }

  async begin(staff: string, request: SaleRequest): Promise<string> {
    if (this.#snapshot.status !== "ready") throw new CartError("not_ready");
    const cart = this.cart(staff);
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

    const key = crypto.randomUUID();
    this.#show(staff, { ...cart, pending: { key, operation, order_id, body, at: new Date().toISOString() } });
    this.#unsent = key;
    this.#recording = this.#write().catch(() => {
      this.#recording = Promise.resolve();
      this.#put(staff, { ...this.cart(staff), pending: null });
      throw new CartError("save_failed");
    });
    await this.#recording;
    return key;
  }

  send(staff: string): Promise<Schemas["Order"]> {
    const { pending } = this.cart(staff);
    if (!pending) return Promise.reject(new CartError("nothing_pending"));
    if (this.#sending && this.#isSending(pending)) return this.#sending.promise;
    const promise = this.#send(staff, pending).finally(() => {
      if (this.#sending?.promise === promise) this.#sending = null;
    });
    this.#sending = { key: pending.key, visit: getSession().visit, promise };
    return promise;
  }

  settle(staff: string, done: boolean): CartError | null {
    if (this.#snapshot.status !== "ready") return new CartError("not_ready");
    const cart = this.cart(staff);
    const { pending } = cart;
    if (!pending) return null;
    if (this.#isSending(pending)) return new CartError("sending");
    const fact = pending.operation === "cancelOrder" ? "cancelled" : "paid";
    this.#put(staff, resolve(cart, pending, done ? fact : "nothing"));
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
    if (session.staff?.id !== staff || session.server_url !== this.server) throw new CartError("wrong_staff");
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
      const paid = pending.operation !== "createOrder" || order.payment_status === "PAID";
      this.#finish(
        staff,
        pending,
        pending.operation === "cancelOrder" ? "cancelled" : paid ? "paid" : "waiting",
        order,
      );
      return order;
    } catch (err) {
      if (isRefused(pending, err, first)) this.#finish(staff, pending, factOf(err));
      throw err;
    } finally {
      unsubscribe();
    }
  }

  #finish(staff: string, pending: Pending, fact: Fact, order?: Schemas["Order"]): void {
    const cart = this.cart(staff);
    if (cart.pending?.key === pending.key) this.#put(staff, resolve(cart, pending, fact, order));
  }

  #refuse(staff: string): CartError | null {
    if (this.#snapshot.status !== "ready") return new CartError("not_ready");
    const { pending, order } = this.cart(staff);
    if (pending) return new CartError("pending");
    return order ? new CartError("order") : null;
  }

  async #load(): Promise<void> {
    this.#set({ status: "loading" });
    try {
      const content = await Files.load(this.#name);
      const file = content === null ? emptyFile : parseFile(content);
      // Bản hỏng có thể chứa khóa chưa rõ kết quả, nên phải giữ được nó rồi mới ghi đè.
      if (!file) await Files.save(`${this.#name}.broken-${Date.now()}`, JSON.stringify(content));
      this.#set({ status: "ready", file: file ?? emptyFile, damaged: !file });
      if (!file) this.#save();
    } catch {
      this.#set({ status: "failed" });
    }
  }

  #put(staff: string, cart: OwnCart, held = this.#snapshot.file.held): void {
    this.#show(staff, cart, held);
    this.#save();
  }

  #show(staff: string, cart: OwnCart, held = this.#snapshot.file.held): void {
    const { [staff]: _, ...others } = this.#snapshot.file.carts;
    this.#set({ file: { version: 1, carts: isEmpty(cart) ? others : { ...others, [staff]: cart }, held } });
  }

  #change(file: CartFile): void {
    this.#set({ file });
    this.#save();
  }

  #set(patch: Partial<Snapshot>): void {
    this.#snapshot = { ...this.#snapshot, ...patch };
    for (const listener of [...this.#listeners]) listener();
  }

  /** Ghi mà không chờ. Lỗi hiện ở `unsaved`, và lần ghi sau ghi lại tất cả. */
  #save(): void {
    void this.#write().catch(() => {});
  }

  /** Xong khi nội dung lúc gọi, hoặc mới hơn, đã nằm trên đĩa. */
  #write(): Promise<void> {
    const version = ++this.#wanted;
    const run = this.#tail.then(async () => {
      if (this.#saved >= version) return;
      const latest = this.#wanted;
      try {
        await Files.save(this.#name, JSON.stringify(this.#snapshot.file));
      } catch (err) {
        this.#set({ unsaved: true });
        throw err;
      }
      this.#saved = latest;
      if (this.#snapshot.unsaved) this.#set({ unsaved: false });
    });
    this.#tail = run.catch(() => {});
    return run;
  }
}

function newHeld(lines: Lines, note: string) {
  return { id: crypto.randomUUID(), at: new Date().toISOString(), note: note.trim(), lines: [...lines] };
}
