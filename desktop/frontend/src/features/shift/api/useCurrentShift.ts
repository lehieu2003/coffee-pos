import { api, ok } from "@/platform/api";
import { useChanges } from "@/platform/changes";
import { useList } from "@/platform/useList";
import type { Shift } from "../model/shift";
import { shiftKeys } from "./queryKeys";

/** Ca chưa chốt của quán, null khi chưa mở ca. Máy khác mở, đếm hay chốt thì tự đọc lại. */
export function useCurrentShift() {
  const list = useList(shiftKeys.current, async (signal) => {
    const { shift } = await ok(api.GET("/v1/shifts/current", { signal }));
    return { shift: shift ?? null };
  });
  useChanges({ shifts: shiftKeys.all });
  return {
    ...list,
    loaded: list.data !== undefined,
    shift: list.data?.shift ?? null,
    /** Hiện ngay ca vừa ghi, rồi đọc lại từ server. */
    saved: (shift: Shift) => {
      // Ca đã chốt thì không còn là ca hiện tại. Chỉ bỏ đúng ca đó, vì máy khác có thể đã mở ca mới.
      if (shift.status !== "CLOSED") list.change(() => ({ shift }));
      else list.change((now) => (now.shift?.id === shift.id ? { shift: null } : now));
      list.reload();
    },
  };
}
