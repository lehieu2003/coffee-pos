/**
 * Giỏ hàng, giỏ lưu chờ và khóa chống trùng của máy bán. Không phụ thuộc màn hình.
 *
 * **Màn bán hàng (Task 6).** Thao tác bị từ chối trả về `CartError` có câu để hiện, và giỏ giữ nguyên:
 *
 *     const cart = useCart();
 *     const refused = cart.add({ product_id, product_name, variant_id, variant_name, modifiers, quantity: 1, note: "" });
 *     if (refused) toast(refused.message);
 *     const { lines } = cart.input(0); // nội dung của quoteOrder; dùng nó làm queryKey
 *     useUnsaved(cart.unsaved && "Đóng khi giỏ hàng chưa lưu được?");
 *
 * Phải hiện `status` là "failed" và `unsaved` kèm nút gọi `retry()`, và `damaged`: giỏ cũ hỏng có thể mất cả khóa, nên
 * nhắc thu ngân tra cứu đơn gần đây trước khi thu lại.
 *
 * **Thu tiền (Task 7).** `begin` ghi khóa xuống đĩa, rồi `send` gửi đúng những gì đã ghi. `send` tự bỏ khóa khi biết chắc
 * kết quả, nên màn hình không tự gọi `api` cho ba việc này và không tự xét lỗi nào là chắc chắn:
 *
 *     const collect = useMutation({
 *       mutationFn: async () => {
 *         await cart.begin({ operation: "createOrder", body: { ...cart.input(quote.total), payment } });
 *         return cart.send(); // thu xong thì giỏ đã trống
 *       },
 *     });
 *
 * Chuyển khoản: `createOrder` không có `payment`, rồi `payOrder` hoặc `cancelOrder` với `order_id`. Trong lúc đó `order` là
 * đơn đang chờ và giỏ bị khóa; thu xong thì giỏ trống, hủy xong thì giỏ mở lại với đủ món.
 *
 * **Chưa rõ kết quả.** Sau lỗi, hoặc khi vừa mở app, mà `pending` còn thì nói "Chưa rõ đã thu tiền hay chưa" và cho bấm để
 * gọi lại `cart.send()`. Lần trước đã ghi thì server trả đúng đơn cũ; **chưa ghi thì server ghi ngay lúc này**, nên chỉ gọi
 * khi thu ngân bấm, không tự gọi lúc mở app.
 *
 * `isExpired(pending)`, hoặc `send` báo `idempotency_conflict`: không gửi lại được. Cho thu ngân tra cứu đơn từ lúc
 * `pending.at` (với `order_id` thì đọc đúng đơn đó), rồi gọi `settle(true)` khi thấy đã ghi, `settle(false)` khi chưa.
 */
import { useEffect, useMemo, useSyncExternalStore } from "react";
import type { Schemas } from "@/lib/api";
import { useSession } from "@/lib/session";
import type { CartError, CartItem, CartLine, HeldCart, OwnCart, Pending, SaleRequest } from "./data";
import { CartStore, orderInput } from "./store";

export { CartError } from "./data";
export type { CartItem, CartLine, HeldCart, Pending, SaleRequest } from "./data";
export { isExpired } from "./request";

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

const stores = new Map<string, CartStore>();

function storeOf(server: string): CartStore {
  const store = stores.get(server) ?? new CartStore(server);
  stores.set(server, store);
  return store;
}

/** Giỏ của người đang đăng nhập, với máy chủ đang dùng. */
export function useCart(): Cart {
  const { server_url, staff } = useSession();
  const store = storeOf(server_url);
  const id = staff?.id ?? "";
  useEffect(() => store.open(), [store]);
  const { status, damaged, unsaved, file } = useSyncExternalStore(store.subscribe, store.snapshot);
  const actions = useMemo(
    () => ({
      add: (item: CartItem) => store.add(id, item),
      setQuantity: (line: string, quantity: number) => store.setQuantity(id, line, quantity),
      replace: (line: string, item: CartItem) => store.replace(id, line, item),
      remove: (line: string) => store.edit(id, (lines) => lines.filter((l) => l.id !== line)),
      clear: () => store.edit(id, () => []),
      hold: (note: string) => store.hold(id, note),
      resume: (held: string) => store.resume(id, held),
      dropHeld: (held: string) => store.dropHeld(held),
      input: (expectedTotal: number) => orderInput(store.cart(id).lines, expectedTotal),
      begin: (request: SaleRequest) => store.begin(id, request),
      send: () => store.send(id),
      settle: (done: boolean) => store.settle(id, done),
      retry: () => store.retry(),
    }),
    [store, id],
  );
  return useMemo(() => {
    const { lines, note, order, pending } = store.cart(id);
    const locked = pending ? "pending" : order ? "order" : null;
    return { status, damaged, unsaved, held: file.held, lines, note, order, pending, locked, ...actions };
  }, [store, id, status, damaged, unsaved, file, actions]);
}

/** Chỉ dành cho test: quên mọi thứ trong bộ nhớ, như khi tắt app. */
export function resetCart(): void {
  stores.clear();
}
