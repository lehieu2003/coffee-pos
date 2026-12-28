import { Files } from "@/generated/mygo";
import { emptyCart, emptyFile, type CartFile, type HeldCart, type OwnCart } from "./data";
import { fileName, parseFile } from "./file";

export interface Snapshot {
  status: "loading" | "ready" | "failed";
  unsaved: boolean;
  file: CartFile;
}

const isEmpty = (cart: OwnCart) =>
  cart.lines.length === 0 && !cart.note && !cart.order && !cart.pending && cart.refused.length === 0;

/**
 * Giỏ và khóa của mọi nhân viên trên máy này với một máy chủ. Tất cả nằm trong một file, vì mỗi lần `Files.save` thay
 * trọn một file: cất giỏ, lấy giỏ, hay bỏ khóa cùng giỏ đều xong cả hoặc chưa làm gì.
 */
export class CartStore {
  readonly #name: string;
  readonly #listeners = new Set<() => void>();
  #snapshot: Snapshot = { status: "loading", unsaved: false, file: emptyFile };
  #loading: Promise<void> | null = null;

  // Các lần ghi xếp hàng. Lần ghi nào cũng ghi bản mới nhất, nên lần đã được ghi kèm thì bỏ qua.
  #tail: Promise<unknown> = Promise.resolve();
  #wanted = 0;
  #saved = 0;

  constructor(readonly server: string) {
    this.#name = fileName(server);
  }

  subscribe = (listener: () => void): (() => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  snapshot = (): Snapshot => this.#snapshot;

  /** Đọc file ở lần gọi đầu tiên. Xong khi đã đọc, kể cả khi đọc lỗi. */
  open(): Promise<void> {
    this.#loading ??= this.#load();
    return this.#loading;
  }

  retry(): void {
    if (this.#snapshot.status === "failed") this.#loading = this.#load();
    else if (this.#snapshot.unsaved) this.save();
  }

  cart(staff: string): OwnCart {
    return this.#snapshot.file.carts[staff] ?? emptyCart;
  }

  async #load(): Promise<void> {
    this.#set({ status: "loading" });
    try {
      const content = await Files.load(this.#name);
      const file = content === null ? emptyFile : parseFile(content);
      // Bản hỏng có thể chứa khóa chưa rõ kết quả, nên phải giữ được nó rồi mới ghi đè.
      if (!file) await Files.save(`${this.#name}.broken-${Date.now()}`, JSON.stringify(content));
      this.#set({ status: "ready", file: file ?? { ...emptyFile, damaged: true } });
      if (!file) this.save();
    } catch {
      this.#set({ status: "failed" });
    }
  }

  /** Đổi giỏ của một người, và các giỏ lưu chờ nếu có, rồi ghi. */
  put(staff: string, cart: OwnCart, held = this.#snapshot.file.held): void {
    this.show(staff, cart, held);
    this.save();
  }

  /** Đổi trong bộ nhớ mà chưa ghi. */
  show(staff: string, cart: OwnCart, held = this.#snapshot.file.held): void {
    const { [staff]: _, ...others } = this.#snapshot.file.carts;
    this.#set({ file: { ...this.#snapshot.file, carts: isEmpty(cart) ? others : { ...others, [staff]: cart }, held } });
  }

  putHeld(held: HeldCart[]): void {
    this.#set({ file: { ...this.#snapshot.file, held } });
    this.save();
  }

  /** Thu ngân đã đọc cảnh báo file hỏng. */
  confirmDamaged(): void {
    if (this.#snapshot.status !== "ready") return;
    this.#set({ file: { ...this.#snapshot.file, damaged: false } });
    this.save();
  }

  #set(patch: Partial<Snapshot>): void {
    this.#snapshot = { ...this.#snapshot, ...patch };
    for (const listener of [...this.#listeners]) listener();
  }

  /** Ghi mà không chờ. Lỗi hiện ở `unsaved`, và lần ghi sau ghi lại tất cả. */
  save(): void {
    void this.write().catch(() => {});
  }

  /** Xong khi nội dung lúc gọi, hoặc mới hơn, đã nằm trên đĩa. */
  write(): Promise<void> {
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
