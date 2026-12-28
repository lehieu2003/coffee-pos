import { useRef, useState } from "react";
import { api, ok } from "@/platform/api";
import { useChanges } from "@/platform/changes";
import { useList } from "@/platform/useList";
import type { Shift } from "../model/shift";
import { shiftKeys } from "./queryKeys";

/** Lịch sử ca, mới nhất trước. Mỗi lần đọc lại đủ các trang đã mở, để danh sách luôn khớp với server. */
export function useHistory() {
  const pages = useRef(1);
  const [growing, setGrowing] = useState(false);
  const list = useList(shiftKeys.history, async (signal) => {
    const shifts: Shift[] = [];
    let cursor: string | undefined;
    for (let page = 0; page < pages.current; page++) {
      // oxlint-disable-next-line no-await-in-loop -- Trang sau cần con trỏ của trang trước.
      const loaded = await ok(api.GET("/v1/shifts", { params: { query: { cursor } }, signal }));
      shifts.push(...loaded.shifts);
      cursor = loaded.next_cursor;
      if (!cursor) break;
    }
    return { shifts, more: cursor !== undefined };
  });
  useChanges({ shifts: shiftKeys.all });
  return {
    ...list,
    shifts: list.data?.shifts,
    more: list.data?.more ?? false,
    /** Đang tải thêm trang. */
    growing,
    grow: () => {
      pages.current++;
      setGrowing(true);
      void list
        .fetchLatest()
        .catch(() => {})
        .finally(() => setGrowing(false));
    },
  };
}
