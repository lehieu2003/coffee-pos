import type { Schemas } from "@/platform/api";
import { Status } from "@/shared/ui/Status";
import type { Shift } from "../model/shift";
import { CloseForm, type CloseFailure } from "./CloseForm";
import { OpenForm } from "./OpenForm";
import { OpenShift } from "./OpenShift";
import { ShiftReport } from "./ShiftReport";

interface CurrentBodyProps {
  /** Null khi chưa mở ca. */
  shift: Shift | null;
  note: string;
  onNote: (note: string) => void;
  busy: boolean;
  /** Còn lần gửi chưa rõ kết quả: chỉ xem được. */
  locked: boolean;
  failure: CloseFailure | null;
  onOpen: (openingCash: number) => void;
  onClose: (body: Schemas["ShiftClose"]) => void;
  onRecount: () => void;
}

/** Nội dung theo trạng thái của ca. */
export function CurrentBody(props: CurrentBodyProps) {
  const { shift, note, onNote, busy, locked, failure, onOpen, onClose, onRecount } = props;
  if (!shift) {
    return locked ? (
      <p className="m-auto text-muted">Hiện không có ca nào đang mở</p>
    ) : (
      <OpenForm busy={busy} failure={failure?.message ?? ""} onOpen={onOpen} />
    );
  }
  if (shift.status === "OPEN") return <OpenShift shift={shift} />;
  return (
    <>
      <div className="shrink-0">
        <Status tone="warning">Đang đếm két</Status>
      </div>
      {locked ? (
        <div className="min-h-0 grow overflow-y-auto @max-split:shrink-0">
          <ShiftReport shift={shift} />
        </div>
      ) : (
        <CloseForm
          shift={shift}
          note={note}
          onNote={onNote}
          busy={busy}
          failure={failure}
          onClose={onClose}
          onRecount={onRecount}
        />
      )}
    </>
  );
}
