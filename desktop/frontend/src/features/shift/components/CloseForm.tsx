import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { useEffect, useEffectEvent, useState } from "react";
import type { Schemas } from "@/platform/api";
import { useForm } from "@/shared/hooks/useForm";
import { Primary, Secondary } from "@/shared/ui/Button";
import { Buttons } from "@/shared/ui/Buttons";
import { Confirm } from "@/shared/ui/Confirm";
import { Notice } from "@/shared/ui/Notice";
import { TextArea } from "@/shared/ui/TextArea";
import { describeDifference, type Shift } from "../model/shift";
import { closeNoteProblem } from "../model/text";
import { ShiftReport } from "./ShiftReport";

/** Lỗi của lần chốt vừa rồi; mỗi lần là một object mới. */
export interface CloseFailure {
  message: string;
  /** Lỗi của ô ghi chú, theo quy tắc của server. */
  onNote: boolean;
}

interface CloseFormProps {
  shift: Shift;
  note: string;
  onNote: (note: string) => void;
  busy: boolean;
  failure: CloseFailure | null;
  onClose: (body: Schemas["ShiftClose"]) => void;
  onRecount: () => void;
}

/** Đã đếm: xem kết quả, ghi chú, rồi chốt hoặc đếm lại. */
export function CloseForm({ shift, note, onNote, busy, failure, onClose, onRecount }: CloseFormProps) {
  const form = useForm(busy);
  // Giữ đúng lần đếm mà người chốt đang thấy lúc bấm: máy khác vừa đếm lại thì server từ chối.
  const [asking, setAsking] = useState<{ count_id: string; result: string } | null>(null);
  const showOnNote = useEffectEvent((message: string) => {
    form.setError("note", message);
    form.focus("note");
  });
  useEffect(() => {
    if (failure?.onNote) showOnNote(failure.message);
  }, [failure]);

  const ask = () => {
    const last = shift.counts.at(-1);
    if (!last || !shift.result || !form.check([["note", closeNoteProblem(note)]])) return;
    const { text } = describeDifference(shift.result.difference);
    setAsking({ count_id: last.id, result: text.toLowerCase() });
  };
  const { ref, ...field } = form.input("note", note, onNote, closeNoteProblem);
  return (
    <>
      <div className="-m-4 min-h-0 grow overflow-y-auto p-4 @max-split:shrink-0">
        <ShiftReport shift={shift}>
          <TextArea label="Ghi chú" ref={ref} {...field} />
        </ShiftReport>
      </div>
      <div className="flex shrink-0 flex-col gap-12 border-t border-line pt-16">
        {failure && !failure.onNote && (
          <Notice tone="danger" icon={WarningCircleIcon} alert>
            {failure.message}
          </Notice>
        )}
        <Buttons>
          <Secondary label="Đếm lại" disabled={busy} onClick={onRecount} />
          <Primary label="Chốt ca" busyLabel="Đang chốt…" busy={busy} onClick={ask} />
        </Buttons>
      </div>
      <Confirm
        open={asking !== null}
        title={`Chốt ca, két ${asking?.result ?? ""}?`}
        message="Ca đã chốt thì không sửa và không đếm lại được."
        action="Chốt ca"
        onConfirm={() => {
          setAsking(null);
          const trimmed = note.trim();
          if (asking) onClose({ count_id: asking.count_id, ...(trimmed && { note: trimmed }) });
        }}
        onCancel={() => setAsking(null)}
      />
    </>
  );
}
