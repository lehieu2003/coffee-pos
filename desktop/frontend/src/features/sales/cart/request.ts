import { api, ok, type Schemas } from "@/platform/api";
import { ApiError } from "@/platform/errors";
import type { Pending } from "./data";

const day = 24 * 60 * 60 * 1000;

/**
 * Khóa đã quá cũ để gửi lại. Server giữ khóa ít nhất 7 ngày; sau đó cùng khóa có thể tạo thêm một đơn. App dừng ở ngày
 * thứ 6, và dừng cả khi giờ của máy lùi về trước lúc tạo khóa hơn một ngày, vì khi đó không biết khóa đã bao lâu.
 */
export function isExpired(pending: Pending): boolean {
  const age = Date.now() - Date.parse(pending.at);
  return !(age > -day && age < 6 * day);
}

/** Gửi đúng khóa và đúng chuỗi đã lưu, không dựng lại nội dung. */
export async function post(pending: Pending, signal: AbortSignal): Promise<Schemas["Order"]> {
  const common = { bodySerializer: () => pending.body, signal };
  const header = { "Idempotency-Key": pending.key };
  const path = { id: pending.order_id ?? "" };
  // `body` chỉ để đúng kiểu và để có Content-Type; `bodySerializer` mới quyết định những gì được gửi.
  const body = JSON.parse(pending.body);
  const calls = {
    createOrder: () => ok(api.POST("/v1/orders", { ...common, params: { header }, body })),
    payOrder: () => ok(api.POST("/v1/orders/{id}/payment", { ...common, params: { header, path }, body })),
    cancelOrder: () => ok(api.POST("/v1/orders/{id}/cancel", { ...common, params: { header, path }, body })),
  };
  const order = await calls[pending.operation]();
  if (typeof order?.id !== "string") throw new ApiError("internal", "Máy chủ trả lời không đúng. Hãy thử lại.", 0);
  return order;
}
