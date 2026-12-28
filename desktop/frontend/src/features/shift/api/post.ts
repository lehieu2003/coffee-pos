import { api, ok } from "@/platform/api";
import { ApiError } from "@/platform/errors";
import type { Pending } from "../model/request";
import type { Shift } from "../model/shift";

/** Gửi đúng khóa và đúng chuỗi đã lưu, không dựng lại nội dung. */
export async function post(pending: Pending): Promise<Shift> {
  const common = { bodySerializer: () => pending.body };
  const header = { "Idempotency-Key": pending.key };
  const params = { header, path: { id: pending.shift_id ?? "" } };
  // `body` chỉ để đúng kiểu và để có Content-Type; `bodySerializer` mới quyết định những gì được gửi.
  const body = JSON.parse(pending.body);
  const calls = {
    openShift: () => ok(api.POST("/v1/shifts", { ...common, params: { header }, body })),
    addCashMovement: () => ok(api.POST("/v1/shifts/{id}/movements", { ...common, params, body })),
    countShift: () => ok(api.POST("/v1/shifts/{id}/counts", { ...common, params, body })),
    closeShift: () => ok(api.POST("/v1/shifts/{id}/close", { ...common, params, body })),
  };
  const shift = await calls[pending.operation]();
  if (typeof shift?.id !== "string") throw new ApiError("internal", "Máy chủ trả lời không đúng. Hãy thử lại.", 0);
  return shift;
}
