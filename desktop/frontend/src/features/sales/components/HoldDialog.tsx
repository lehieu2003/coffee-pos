import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { type FormEvent, useRef, useState } from "react";
import { Primary, Secondary } from "@/shared/ui/Button";
import { Buttons } from "@/shared/ui/Buttons";
import { Dialog } from "@/shared/ui/Dialog";
import { Input } from "@/shared/ui/Input";
import { Notice } from "@/shared/ui/Notice";
import { maxNote } from "../model/choice";

interface HoldDialogProps {
  /** Ghi chú của lần cất trước, để không phải gõ lại. */
  note: string;
  /** Cất đơn. Trả về câu báo lỗi khi không cất được, rỗng khi xong. */
  onHold: (note: string) => string;
  onClose: () => void;
}

/** Hộp hỏi ghi chú khi lưu chờ. Không cần ghi chú thì bấm "Lưu chờ" luôn. */
export function HoldDialog({ note, onHold, onClose }: HoldDialogProps) {
  const [text, setText] = useState(note);
  const [failure, setFailure] = useState("");
  const input = useRef<HTMLInputElement>(null);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    const refused = onHold(text);
    if (refused) setFailure(refused);
    else onClose();
  };
  return (
    <Dialog open title="Lưu chờ đơn này" onClose={onClose} first={input}>
      <form noValidate onSubmit={submit} className="flex flex-col gap-16">
        <Input
          label="Ghi chú"
          placeholder="Tên khách hoặc số bàn"
          maxLength={maxNote}
          value={text}
          onChange={setText}
          ref={input}
        />
        {failure && (
          <Notice tone="danger" icon={WarningCircleIcon} alert>
            {failure}
          </Notice>
        )}
        <Buttons>
          <Secondary label="Hủy" onClick={onClose} />
          <Primary label="Lưu chờ" submit />
        </Buttons>
      </form>
    </Dialog>
  );
}
