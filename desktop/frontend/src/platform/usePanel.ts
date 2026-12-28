import { type MutationKey, useQueryClient } from "@tanstack/react-query";
import { useId, useRef, useState } from "react";
import { askUnsaved } from "./unsaved";

/**
 * Khung chi tiết của một màn: mở, đóng, và hỏi về nội dung chưa lưu trước khi rời. `T` nói khung đang mở gì; mỗi lần mở
 * là một `key` mới, để form luôn bắt đầu từ nội dung vừa mở.
 */
export function usePanel<T extends object>() {
  const client = useQueryClient();
  const id = useId();
  const [panel, setPanel] = useState<(T & { key: number }) | null>(null);
  const last = useRef(0);
  /** `mutationKey` của mọi việc mà form gửi. Riêng cho mỗi lần mở màn. */
  const saving: MutationKey = ["saving", id];
  const isSaving = () => client.isMutating({ mutationKey: saving }) > 0;
  return {
    panel,
    saving,
    isSaving,
    /** Mở khung mà không hỏi. */
    open: (subject: T) => setPanel({ ...subject, key: ++last.current }),
    /** Đóng khung mà không hỏi. */
    close: () => setPanel(null),
    /** Chạy `leave` ngay, hoặc sau khi hỏi. Đang gửi thì không rời được, để kết quả còn chỗ hiện. */
    guard: (leave: () => void) => {
      if (!isSaving()) askUnsaved(leave);
    },
  };
}
