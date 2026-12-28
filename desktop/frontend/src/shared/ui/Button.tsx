import type { Icon } from "@phosphor-icons/react/dist/lib/types";
import type { KeyboardEvent, MouseEvent, Ref } from "react";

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
  /** Chiếm hết bề ngang. */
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

/**
 * Bỏ qua Enter và phím cách đang được giữ. Việc của phím vừa bấm có thể đưa focus sang nút, và phím còn giữ thì không
 * được làm luôn việc của nút đó. Nút ở đây đã có sẵn; ô một dòng mà Enter là "Lưu" và hàng bấm được thì tự gắn.
 */
export function ignoreHeld(event: KeyboardEvent): void {
  if (event.repeat && (event.key === "Enter" || event.key === " ")) event.preventDefault();
}

/**
 * WebKit trên macOS không đưa focus vào nút khi bấm chuột, nên hộp thoại đóng lại không biết trả focus về đâu. Enter
 * trong ô nhập cũng bấm nút gửi, với detail là 0, và khi đó con trỏ phải ở lại ô. Nút ở đây đã có sẵn; `<button>` tự
 * viết thì tự gọi.
 */
export function takeFocus(event: MouseEvent<HTMLButtonElement>): void {
  if (event.detail > 0) event.currentTarget.focus();
}

/** Biểu tượng cỡ 20 theo màu chữ. Trình đọc màn hình bỏ qua nó, nên luôn đặt cạnh chữ hoặc trong phần tử có nhãn. */
export function Glyph({ icon: Shape }: { icon: Icon }) {
  return <Shape size={20} aria-hidden className="shrink-0" />;
}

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
      className={`flex shrink-0 items-center justify-center gap-8 rounded-control border px-16 font-semibold whitespace-nowrap transition-colors disabled:opacity-50 aria-disabled:cursor-progress ${large ? "min-h-56" : "min-h-44"} ${wide ? "w-full" : ""} ${looks[look]}`}
    >
      {icon && <Glyph icon={icon} />}
      <span className="grid justify-items-center">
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

interface IconButtonProps {
  label: string;
  icon: Icon;
  onClick: () => void;
  disabled?: boolean;
  ref?: Ref<HTMLButtonElement>;
}

/** Nút chỉ có biểu tượng; `label` dành cho trình đọc màn hình và chú thích khi rê chuột. */
export function IconButton({ label, icon, onClick, disabled, ref }: IconButtonProps) {
  return (
    <button
      ref={ref}
      type="button"
      aria-label={label}
      title={label}
      disabled={disabled}
      onKeyDown={ignoreHeld}
      onClick={(event) => {
        takeFocus(event);
        onClick();
      }}
      className="flex size-44 shrink-0 items-center justify-center rounded-control transition-colors hover:bg-surface-hover active:bg-surface-pressed disabled:opacity-50"
    >
      <Glyph icon={icon} />
    </button>
  );
}
