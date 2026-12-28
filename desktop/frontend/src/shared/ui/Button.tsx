/* oxlint-disable react/no-multi-comp -- Bốn kiểu của cùng một nút, mỗi kiểu một dòng. */
import type { Icon } from "@phosphor-icons/react/dist/lib/types";
import type { Ref } from "react";
import { ignoreHeld, takeFocus } from "./press";
import { Glyph } from "./Glyph";

export interface ButtonProps {
  /** Việc nút này làm. */
  label: string;
  /** Tên đầy đủ cho trình đọc màn hình khi nhiều nút cùng chữ, như "Bỏ size 2". Phải chứa `label`. */
  name?: string;
  /** Biểu tượng đứng trước chữ. */
  icon?: Icon;
  /** Đang gửi: nút bị khóa, đổi chữ thành `busyLabel`, giữ nguyên bề rộng và focus. */
  busy?: boolean;
  busyLabel?: string;
  disabled?: boolean;
  /** Nút gửi form; mặc định là nút thường. */
  submit?: boolean;
  /** Chiếm hết bề ngang của chỗ chứa. Chữ to không vừa thì xuống dòng. */
  wide?: boolean;
  /** Cao 56, cho nút thu tiền và nút của màn pha chế. */
  large?: boolean;
  onClick?: () => void;
  ref?: Ref<HTMLButtonElement>;
}

const looks = {
  primary: "bg-accent text-on-accent border-accent hover:bg-accent-hover active:bg-accent-pressed",
  secondary: "bg-page text-ink border-field hover:bg-surface-hover active:bg-surface-pressed",
  danger: "bg-danger text-on-danger border-danger hover:bg-danger-hover active:bg-danger-pressed",
  dangerOutline: "text-danger border-danger hover:bg-danger-tint active:bg-danger active:text-on-danger",
};

function Button({ look, ...props }: ButtonProps & { look: keyof typeof looks }) {
  const { label, name, icon, busy = false, busyLabel = label, disabled, submit, wide, large, onClick, ref } = props;
  return (
    <button
      ref={ref}
      type={submit ? "submit" : "button"}
      aria-label={name}
      disabled={disabled}
      // Nút đang gửi vẫn giữ focus, nên khóa bằng aria-disabled thay vì disabled.
      aria-disabled={busy || undefined}
      onKeyDown={ignoreHeld}
      onClick={(event) => {
        takeFocus(event);
        if (busy) event.preventDefault();
        else onClick?.();
      }}
      className={`flex shrink-0 items-center justify-center gap-8 rounded-control border px-16 font-semibold transition-colors disabled:opacity-50 aria-disabled:cursor-progress ${large ? "min-h-56" : "min-h-44"} ${wide ? "w-full py-8" : "whitespace-nowrap"} ${looks[look]}`}
    >
      {icon && <Glyph icon={icon} />}
      <span className="grid min-w-0 justify-items-center text-center wrap-anywhere">
        {/* Giữ chỗ cho câu còn lại, để đổi chữ không làm nút đổi bề rộng. */}
        {busyLabel !== label && (
          <span aria-hidden className="invisible col-start-1 row-start-1">
            {busy ? label : busyLabel}
          </span>
        )}
        <span className="col-start-1 row-start-1">{busy ? busyLabel : label}</span>
      </span>
    </button>
  );
}

/** Nút chính. Mỗi màn hình có đúng một nút: khung chi tiết đang mở thì đó là "Lưu". */
export const Primary = (props: ButtonProps) => <Button look="primary" {...props} />;

/** Nút phụ. */
export const Secondary = (props: ButtonProps) => <Button look="secondary" {...props} />;

/** Nút mở việc nguy hiểm, như "Khóa tài khoản", đặt cách xa nút chính. Bấm nó thì hỏi lại bằng `Confirm`. */
export const DangerOutline = (props: ButtonProps) => <Button look="dangerOutline" {...props} />;

/** Nút nền đặc màu nguy hiểm. Chỉ `Confirm` được dùng. */
export const Danger = (props: ButtonProps) => <Button look="danger" {...props} />;
