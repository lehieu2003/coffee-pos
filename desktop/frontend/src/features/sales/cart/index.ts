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
 * nhắc thu ngân tra cứu đơn gần đây trước khi thu lại, rồi gọi `confirmDamaged()` khi thu ngân xác nhận đã đọc.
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
 * **Tra cứu rồi `settle`.** Sau bất kỳ lần gửi lại nào mà `pending` vẫn còn (mất mạng mãi, 500, 403, `idempotency_conflict`,
 * nội dung bị từ chối), và khi `isExpired(pending)`, phải có thêm nút "Tra cứu đơn", nếu không giỏ bị khóa mãi. Có
 * `pending.order_id` thì đọc đúng đơn đó; không có thì cho thu ngân chọn trong các đơn từ lúc `pending.at`:
 *
 *     const refused = cart.settle(order); // hoặc settle(null) khi thu ngân đã xem và xác nhận không có đơn
 *
 * Giỏ có `order` mà đơn đó đã đổi ở máy khác, hoặc không còn trên server, thì cũng dùng `settle`.
 *
 * Sau `settle(null)` của `createOrder`, thu lại đúng nội dung đó thì vẫn dùng khóa cũ, nên nhìn sót đơn hay yêu cầu đến muộn
 * đều không thành hai đơn.
 *
 * **Rủi ro còn lại.** Yêu cầu còn trên đường mà thu ngân đã bán theo cách khác thì khi nó đến vẫn có thể tạo thêm một đơn:
 * nội dung đã đổi (thêm món, tổng mới, tiền khách đưa khác, đổi cách trả), giỏ đã được cất hay xóa, hoặc đã có hơn 5 nội
 * dung khác nhau bị từ chối.
 *
 * **Màn đổi máy chủ (Task 8)** hỏi `await hasPending(server_url)` trước khi đổi.
 */
export type { CartItem, CartLine, FoundOrder, HeldCart, Pending, SaleRequest } from "./data";
export { CartError } from "./errors";
export { isExpired } from "./request";
export { type UndoCart, useUndoCart } from "./use-undo";
export { hasPending, resetCart, useCart, type Cart } from "./use-cart";
