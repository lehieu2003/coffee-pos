import { useEffect, useRef, useState } from "react";
import { useSession } from "@/platform/session";
import { useUnsaved } from "@/platform/unsaved";
import { ApiError } from "@/platform/errors";
import { toast } from "@/shared/ui/toast";
import type { Outcome } from "./api/sender";
import { useCurrentShift } from "./api/useCurrentShift";
import { useShiftWork } from "./api/useShiftWork";
import { useWaitingOrders } from "./api/useWaitingOrders";
import type { CloseFailure } from "./components/CloseForm";
import { type Draft, emptyDraft } from "./model/draft";
import type { ShiftRequest } from "./model/request";

/** Ca hiện tại cùng việc dở trên máy này, và điều màn hình làm sau mỗi lần gửi. */
export function useShiftDesk() {
  const { can } = useSession();
  const current = useCurrentShift();
  const work = useShiftWork();
  const { shift } = current;
  const [failure, setFailure] = useState<CloseFailure | null>(null);
  const draft = shift && work.draft?.shift_id === shift.id ? work.draft : null;
  const counting = shift !== null && draft !== null && draft.counting && !work.uncertain && !work.closed;
  const waiting = useWaitingOrders(counting && shift.status === "OPEN" && can("orders.read"));
  useUnsaved(
    work.unsaved && {
      title: "Rời đi khi chưa lưu được xuống máy này?",
      message: "Số đang đếm và ghi chú có thể mất khi tắt app.",
      action: "Vẫn rời đi",
    },
  );

  // Ca biến mất mà không phải do người này chốt thì phải nói, vì màn đổi hẳn sang "Chưa mở ca".
  const seen = useRef(shift !== null);
  const mine = work.busy || work.uncertain !== null || work.closed !== null;
  useEffect(() => {
    if (!current.loaded) return;
    if (seen.current && !shift && !mine) toast("Ca vừa được chốt ở máy khác");
    seen.current = shift !== null;
  }, [current.loaded, shift, mine]);

  const follow = (outcome: Outcome) => {
    if (outcome.kind === "done") {
      const { shift: saved, operation, replay } = outcome;
      // Câu trả lời của lần gửi lại có thể đã cũ, nên không đưa vào màn.
      if (replay && saved.status !== "CLOSED") current.reload();
      else current.saved(saved);
      // Mở ca, đếm và chốt thì cả màn đổi, nên không cần lời báo; nó còn che cảnh báo ngừng bán.
      if (operation === "addCashMovement") toast("Đã ghi thu, chi khác");
      return;
    }
    const { error, kind } = outcome;
    current.recover(error);
    if (kind !== "refused") return;
    waiting.reload();
    setFailure({ message: error.message, onNote: error instanceof ApiError && error.field === "note" });
    // Màn mở ca biến mất khi ca của máy khác hiện ra, nên lời báo phải nằm ngoài nó.
    if (error instanceof ApiError && error.code === "shift_already_open") toast(error.message, { error: true });
  };
  /** Gửi một việc ghi. Trả về true khi không còn gì để sửa ở form: đã ghi, hoặc chưa rõ và chuyển sang lời báo chung. */
  const send = async (request: ShiftRequest): Promise<boolean> => {
    setFailure(null);
    const outcome = await work.submit(request);
    follow(outcome);
    return outcome.kind !== "refused";
  };
  const resend = async () => {
    setFailure(null);
    const outcome = await work.resend();
    if (outcome) follow(outcome);
  };
  /** Đổi số đang đếm hoặc ghi chú của ca hiện tại. */
  const edit = (change: (draft: Draft) => Draft) => {
    if (shift) work.setDraft(change(draft ?? emptyDraft(shift.id)));
  };

  return {
    current,
    work,
    shift,
    draft,
    counting,
    waiting: waiting.orders,
    failure,
    clearFailure: () => setFailure(null),
    send,
    resend,
    edit,
  };
}
