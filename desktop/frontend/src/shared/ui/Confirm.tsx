import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { useRef } from "react";
import { Danger, Primary, Secondary } from "./Button";
import { Dialog } from "./Dialog";
import { Notice } from "./Feedback";

interface ConfirmProps {
  open: boolean;
  /** Câu hỏi có tên đối tượng, như "Khóa tài khoản Lan (lan)?". */
  title: string;
  /** Điều sẽ xảy ra. */
  message?: string;
  /** Chữ trên nút làm việc đó, ghi đúng việc, như "Khóa tài khoản". */
  action: string;
  /** Đang gửi: hai nút bị khóa và Esc không đóng, vì yêu cầu có thể đã đến server. */
  busy?: boolean;
  busyLabel?: string;
  /** Nút màu nguy hiểm, và focus nằm sẵn ở "Hủy". */
  dangerous?: boolean;
  /** Lỗi của lần gửi vừa rồi, hiện trong hộp. */
  failure?: string;
  /** Màn hình tự đóng hộp: ngay ở đây, hoặc khi gửi xong. */
  onConfirm: () => void;
  onCancel: () => void;
}

/** Hộp hỏi lại trước một việc. Esc và bấm ra ngoài là "Hủy". */
export function Confirm(props: ConfirmProps) {
  const { open, title, message, action, busy = false, busyLabel, dangerous, failure, onConfirm, onCancel } = props;
  const first = useRef<HTMLButtonElement>(null);
  const cancel = () => {
    if (!busy) onCancel();
  };
  const Action = dangerous ? Danger : Primary;
  return (
    <Dialog open={open} title={title} message={message} onClose={cancel} first={first} alert>
      {failure && (
        <Notice tone="danger" icon={WarningCircleIcon} alert>
          {failure}
        </Notice>
      )}
      <div className="flex justify-end gap-12 pt-8">
        <Secondary label="Hủy" busy={busy} onClick={cancel} ref={dangerous ? first : undefined} />
        <Action
          label={action}
          busy={busy}
          busyLabel={busyLabel}
          onClick={onConfirm}
          ref={dangerous ? undefined : first}
        />
      </div>
    </Dialog>
  );
}
