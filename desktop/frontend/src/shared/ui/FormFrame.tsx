import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import type { FormEvent, KeyboardEvent, ReactNode, Ref } from "react";
import { Primary, Secondary } from "./Button";
import { Buttons } from "./Buttons";
import { Detail } from "./Detail";
import { Notice } from "./Notice";

interface FormFrameProps {
  title: string;
  /** Có việc của form chưa xong: mọi nút bị khóa. */
  busy: boolean;
  /** Việc đó là của nút chính, nên nút đổi chữ. */
  saving: boolean;
  /** Lỗi chung, hiện ngay trên nút chính. Lỗi của một ô thì hiện dưới ô đó. */
  failure: string;
  /** Lời báo khác, đứng trên lỗi. */
  notice?: ReactNode;
  save?: string;
  savingLabel?: string;
  saveRef: Ref<HTMLButtonElement>;
  /** Việc của nút phụ; mặc định là "Hủy", làm như "Đóng". */
  back?: { label: string; onClick: () => void };
  onSubmit: () => void;
  onClose: () => void;
  children: ReactNode;
}

/** Enter đang giữ trong ô một dòng không lưu lại lần nữa. */
function ignoreHeldEnter(event: KeyboardEvent): void {
  if (event.repeat && event.key === "Enter" && event.target instanceof HTMLInputElement) event.preventDefault();
}

/** Khung chi tiết của một form: các ô ở giữa, lời báo và hai nút luôn thấy ở dưới. Enter trong ô một dòng là nút chính. */
export function FormFrame(props: FormFrameProps) {
  const { title, busy, saving, failure, notice, save = "Lưu", savingLabel = "Đang lưu…", saveRef } = props;
  const { onSubmit, onClose, back = { label: "Hủy", onClick: onClose }, children } = props;
  const submit = (event: FormEvent) => {
    event.preventDefault();
    onSubmit();
  };
  return (
    // oxlint-disable-next-line jsx-a11y/no-noninteractive-element-interactions -- Phím nổi lên từ các ô bên trong.
    <form noValidate onSubmit={submit} onKeyDown={ignoreHeldEnter} className="contents">
      <Detail
        title={title}
        onClose={onClose}
        footer={
          <>
            {notice}
            {failure && (
              <Notice tone="danger" icon={WarningCircleIcon} alert>
                {failure}
              </Notice>
            )}
            <Buttons>
              <Secondary {...back} disabled={busy} />
              <Primary
                label={save}
                busyLabel={savingLabel}
                submit
                busy={saving}
                disabled={busy && !saving}
                ref={saveRef}
              />
            </Buttons>
          </>
        }
      >
        {children}
      </Detail>
    </form>
  );
}
