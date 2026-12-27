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
export type { CartItem, CartLine, HeldCart, Pending, SaleRequest } from "./data";
export { CartError } from "./errors";
export { isExpired } from "./request";
export { resetCart, useCart, type Cart } from "./use-cart";
