import { ignoreHeld, takeFocus } from "./Button";

interface SwitchProps {
  /** Dành cho trình đọc màn hình, nên đặt công tắc cạnh chữ nói rõ trạng thái. */
  label: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
  disabled?: boolean;
  /** Công tắc trong hàng của `Table` nhận giá trị mà bảng đưa. */
  tabIndex?: number;
}

/** Công tắc có tác dụng ngay khi bấm. Lựa chọn chờ bấm "Lưu" thì dùng ô đánh dấu. */
export function Switch({ label, checked, onChange, disabled, tabIndex }: SwitchProps) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      tabIndex={tabIndex}
      onKeyDown={ignoreHeld}
      onClick={(event) => {
        takeFocus(event);
        onChange(!checked);
      }}
      className="group flex size-44 shrink-0 items-center justify-center rounded-control disabled:opacity-50"
    >
      <span className="flex h-24 w-44 items-center rounded-round bg-field p-4 transition-colors group-aria-checked:justify-end group-aria-checked:bg-accent">
        <span className="size-16 rounded-round bg-page" />
      </span>
    </button>
  );
}
