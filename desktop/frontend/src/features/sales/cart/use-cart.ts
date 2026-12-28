import { useEffect, useMemo, useSyncExternalStore } from "react";
import type { Schemas } from "@/platform/api";
import { useSession } from "@/platform/session";
import type { CartItem, CartLine, FoundOrder, HeldCart, OwnCart, Pending, SaleRequest } from "./data";
import { CartEditor } from "./editor";
import type { CartError } from "./errors";
import { orderInput } from "./lines";
import { isExpired } from "./request";
import { CartSale } from "./sale";
import { CartStore } from "./store";

export interface Cart {
  /** Chỉ "ready" mới dùng được giỏ. "failed" là không đọc được file; gọi `retry`. */
  status: "loading" | "ready" | "failed";
  /**
   * File cũ bị hỏng: giỏ bắt đầu trống và bản hỏng được giữ lại trên máy. Cảnh báo này chung cho cả máy và còn sau khi mở
   * lại app, đến khi gọi `confirmDamaged`.
   */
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
  /** Đưa dòng vừa bỏ về chỗ `at`. Chỉ gọi khi giỏ vẫn là đơn mà dòng đó thuộc về. */
  restore(line: CartLine, at: number): CartError | null;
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
  /**
   * Báo điều thu ngân đã thấy khi tra cứu: đơn vừa đọc từ server, hoặc null khi đã xem mà không có. Bỏ khóa, rồi cập nhật
   * giỏ theo trạng thái của đơn: đã trả thì trống, còn chờ thì nhớ đơn đó, đã hủy hay không có thì giỏ mở lại. Không còn
   * khóa thì cập nhật `order`. Trả về `wrong_order` khi đơn không thể là của lần gửi này. Không gọi tự động với null.
   */
  settle(found: FoundOrder | null): CartError | null;
  /** Thu ngân đã đọc cảnh báo `damaged`. */
  confirmDamaged(): void;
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
  useEffect(() => void store.open(), [store]);
  const { status, unsaved, file } = useSyncExternalStore(store.subscribe, store.snapshot);
  const actions = useMemo(
    () => ({
      add: (item: CartItem) => editor.add(id, item),
      setQuantity: (line: string, quantity: number) => editor.setQuantity(id, line, quantity),
      replace: (line: string, item: CartItem) => editor.replace(id, line, item),
      remove: (line: string) => editor.edit(id, (lines) => lines.filter((l) => l.id !== line)),
      restore: (line: CartLine, at: number) => editor.restore(id, line, at),
      clear: () => editor.edit(id, () => []),
      hold: (note: string) => editor.hold(id, note),
      resume: (held: string) => editor.resume(id, held),
      dropHeld: (held: string) => editor.dropHeld(held),
      input: (expectedTotal: number) => orderInput(store.cart(id).lines, expectedTotal),
      begin: (request: SaleRequest) => sale.begin(id, request),
      send: () => sale.send(id),
      settle: (found: FoundOrder | null) => sale.settle(id, found),
      confirmDamaged: () => store.confirmDamaged(),
      retry: () => store.retry(),
    }),
    [store, editor, sale, id],
  );
  return useMemo(() => {
    const { lines, note, order, pending } = store.cart(id);
    const locked = pending ? "pending" : order ? "order" : null;
    return { status, unsaved, damaged: file.damaged, held: file.held, lines, note, order, pending, locked, ...actions };
  }, [store, id, status, unsaved, file, actions]);
}

/**
 * Cho biết máy này còn việc ghi chưa rõ kết quả với máy chủ `server_url`, của bất kỳ nhân viên nào. Không đọc được file, hoặc
 * file từng hỏng mà chưa ai xác nhận, thì cũng trả true vì không biết chắc. Tính cả khóa bị từ chối còn dùng lại được:
 * yêu cầu của nó có thể đến sau, và đổi máy chủ thì không còn khóa để gộp. Bán xong hoặc xóa giỏ thì hết.
 *
 * Hỏi trước khi đổi máy chủ: khóa nằm theo địa chỉ, nên đổi sang tên khác của cùng một máy cũng làm nó không còn thấy.
 */
export async function hasPending(server_url: string): Promise<boolean> {
  const { store } = cartOf(server_url);
  await store.open();
  const { status, file } = store.snapshot();
  const waiting = Object.values(file.carts).some((c) => c.pending || c.refused.some((p) => !isExpired(p)));
  return status !== "ready" || file.damaged || waiting;
}

/** Chỉ dành cho test: quên mọi thứ trong bộ nhớ, như khi tắt app. */
export function resetCart(): void {
  opened.clear();
}
