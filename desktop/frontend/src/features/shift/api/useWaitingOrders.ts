import { api, ok, type Schemas } from "@/platform/api";
import { useChanges } from "@/platform/changes";
import { useList } from "@/platform/useList";
import { shiftKeys } from "./queryKeys";

/**
 * Các đơn chờ thanh toán, vì còn đơn như vậy thì không đếm két được. Không lọc theo ngày: đơn có thể được tạo từ trước nửa
 * đêm. `wanted` là false thì không đọc gì.
 */
export function useWaitingOrders(wanted: boolean) {
  const { data, reload } = useList(shiftKeys.waiting(wanted), async (signal): Promise<Schemas["Order"][]> => {
    if (!wanted) return [];
    const query = { status: "PENDING_PAYMENT" } as const;
    return (await ok(api.GET("/v1/orders", { params: { query }, signal }))).orders;
  });
  useChanges({ orders: shiftKeys.orders });
  return { orders: data ?? [], reload };
}
