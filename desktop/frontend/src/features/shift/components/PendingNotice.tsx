import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { useState } from "react";
import type { ApiError } from "@/platform/errors";
import { Primary, Secondary } from "@/shared/ui/Button";
import { Confirm } from "@/shared/ui/Confirm";
import { Notice } from "@/shared/ui/Notice";
import { adviseResend, describePending } from "../model/describe";
import type { Pending } from "../model/request";

interface PendingNoticeProps {
  pending: Pending;
  problem: ApiError | null;
  expired: boolean;
  droppable: boolean;
  busy: boolean;
  onResend: () => void;
  onDrop: () => void;
}

const drop = "Bỏ lần gửi này";

/** Lần gửi chưa rõ đã được ghi hay chưa: nói đúng như vậy, và gửi lại là nút chính của màn. */
export function PendingNotice({ pending, problem, expired, droppable, busy, onResend, onDrop }: PendingNoticeProps) {
  const [asking, setAsking] = useState(false);
  return (
    <div className="flex w-full shrink-0 flex-col gap-12">
      <Notice tone="warning" icon={WarningCircleIcon} alert>
        <span className="block font-semibold">{describePending(pending)}</span>
        <span className="block font-normal">
          {expired
            ? "Lần gửi này đã quá lâu nên không gửi lại được. Hãy xem ca hiện tại để biết đã ghi hay chưa."
            : adviseResend(pending.operation, problem)}
        </span>
      </Notice>
      <div className="flex flex-wrap justify-end gap-12">
        {droppable && <Secondary label={drop} disabled={busy} onClick={() => setAsking(true)} />}
        {!expired && <Primary label="Gửi lại" busy={busy} busyLabel="Đang gửi…" onClick={onResend} />}
      </div>
      <Confirm
        open={asking}
        title="Bỏ lần gửi chưa rõ kết quả?"
        message="Việc đó có thể đã được ghi. Hãy xem ca hiện tại trước, để không ghi thêm lần nữa."
        action={drop}
        dangerous
        onConfirm={() => {
          setAsking(false);
          onDrop();
        }}
        onCancel={() => setAsking(false)}
      />
    </div>
  );
}
