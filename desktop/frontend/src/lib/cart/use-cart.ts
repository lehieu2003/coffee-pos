import { useEffect, useMemo, useSyncExternalStore } from "react";
import type { Schemas } from "@/lib/api";
import { useSession } from "@/lib/session";
import type { CartItem, CartLine, HeldCart, OwnCart, Pending, SaleRequest } from "./data";
import { CartEditor } from "./editor";
import type { CartError } from "./errors";
import { orderInput } from "./lines";
import { CartSale } from "./sale";
import { CartStore } from "./store";

export interface Cart {
  /** Chỉ "ready" mới dùng được giỏ. "failed" là không đọc được file; gọi `retry`. */
  status: "loading" | "ready" | "failed";
  /** File cũ bị hỏng: giỏ bắt đầu trống và bản hỏng được giữ lại trên máy. */
  damaged: boolean;
  /** Lần ghi gần nhất bị lỗi: thay đổi chỉ còn trong bộ nhớ. */
  unsaved: boolean;
  lines: readonly CartLine[];
  /** Ghi chú của giỏ lưu chờ vừa lấy lại, để điền sẵn khi cất lại. */
  note: string;
  /** Đơn tạo từ giỏ này và đang chờ thanh toán. */
  order: OwnCart["order"];
  /** Các giỏ lưu chờ, chung cho mọi người dùng máy này. */
  held: readonly HeldCart[];
  /** Việc ghi chưa rõ kết quả của người đang dùng; cũng có trong lúc đang gửi. */
  pending: Pending | null;
  /** Lý do không đổi hay cất được giỏ, hoặc null. */
  locked: "pending" | "order" | null;

  /** Thêm món; giống hệt một dòng đã có thì cộng số lượng. */
  add(item: CartItem): CartError | null;
  setQuantity(id: string, quantity: number): CartError | null;
  /** Thay nội dung một dòng sau khi sửa; thành giống dòng khác thì gộp vào dòng đó. */
  replace(id: string, item: CartItem): CartError | null;
  remove(id: string): CartError | null;
  clear(): CartError | null;
  /** Cất giỏ. Máy giữ tối đa 20 giỏ. */
  hold(note: string): CartError | null;
  /** Lấy lại một giỏ. Giỏ hiện tại có món thì được cất vào chỗ đó. */
  resume(id: string): CartError | null;
  dropHeld(id: string): CartError | null;

  /** Nội dung của `createOrder`, chưa có `payment`. */
  input(expectedTotal: number): Schemas["OrderInput"];
  /**
   * Ghi khóa và nguyên văn nội dung xuống đĩa rồi trả về khóa. Gọi lại với cùng nội dung thì trả khóa cũ. Ném `CartError`
   * khi không ghi được, hoặc khi còn việc khác chưa rõ kết quả; khi đó chưa có gì được gửi.
   */
  begin(request: SaleRequest): Promise<string>;
  /**
   * Gửi, hoặc gửi lại, việc đang ở `pending`. Ném `ApiError` như `ok`; sau lỗi, `pending` còn nghĩa là chưa rõ kết quả.
   * Ném `CartError` khi không được gửi, như khóa quá hạn.
   */
  send(): Promise<Schemas["Order"]>;
  /** Bỏ khóa sau khi thu ngân đã tự kiểm tra trên server. `done` là việc đó đã được ghi. Không gọi tự động. */
  settle(done: boolean): CartError | null;
  /** Đọc lại hoặc ghi lại file sau khi lỗi. */
  retry(): void;
}

const open = (server: string) => {
  const store = new CartStore(server);
  return { store, editor: new CartEditor(store), sale: new CartSale(store) };
};

const opened = new Map<string, ReturnType<typeof open>>();

function cartOf(server: string) {
  const cart = opened.get(server) ?? open(server);
  opened.set(server, cart);
  return cart;
}

/** Giỏ của người đang đăng nhập, với máy chủ đang dùng. */
export function useCart(): Cart {
  const { server_url, staff } = useSession();
  const { store, editor, sale } = cartOf(server_url);
  const id = staff?.id ?? "";
  useEffect(() => store.open(), [store]);
  const { status, damaged, unsaved, file } = useSyncExternalStore(store.subscribe, store.snapshot);
  const actions = useMemo(
    () => ({
      add: (item: CartItem) => editor.add(id, item),
      setQuantity: (line: string, quantity: number) => editor.setQuantity(id, line, quantity),
      replace: (line: string, item: CartItem) => editor.replace(id, line, item),
      remove: (line: string) => editor.edit(id, (lines) => lines.filter((l) => l.id !== line)),
      clear: () => editor.edit(id, () => []),
      hold: (note: string) => editor.hold(id, note),
      resume: (held: string) => editor.resume(id, held),
      dropHeld: (held: string) => editor.dropHeld(held),
      input: (expectedTotal: number) => orderInput(store.cart(id).lines, expectedTotal),
      begin: (request: SaleRequest) => sale.begin(id, request),
      send: () => sale.send(id),
      settle: (done: boolean) => sale.settle(id, done),
      retry: () => store.retry(),
    }),
    [store, editor, sale, id],
  );
  return useMemo(() => {
    const { lines, note, order, pending } = store.cart(id);
    const locked = pending ? "pending" : order ? "order" : null;
    return { status, damaged, unsaved, held: file.held, lines, note, order, pending, locked, ...actions };
  }, [store, id, status, damaged, unsaved, file, actions]);
}

/** Chỉ dành cho test: quên mọi thứ trong bộ nhớ, như khi tắt app. */
export function resetCart(): void {
  opened.clear();
}
