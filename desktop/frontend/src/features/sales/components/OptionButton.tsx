import type { Ref } from "react";
import { formatMoney } from "@/shared/format/money";
import { ignoreHeld, takeFocus } from "@/shared/ui/press";
import { Status } from "@/shared/ui/Status";

interface OptionButtonProps {
  name: string;
  /** Giá của size, hoặc tiền thêm của tùy chọn. */
  price: number;
  /** Viết giá thành tiền thêm, như +5.000đ, và bỏ khi bằng 0. */
  extra?: boolean;
  chosen: boolean;
  soldOut?: boolean;
  disabled?: boolean;
  onClick: () => void;
  ref?: Ref<HTMLButtonElement>;
}

/** Một size hoặc một tùy chọn; bấm để chọn, bấm lại để bỏ. */
export function OptionButton({ name, price, extra, chosen, soldOut, disabled, onClick, ref }: OptionButtonProps) {
  const money = extra ? (price > 0 ? `+${formatMoney(price)}` : "") : formatMoney(price);
  return (
    <button
      ref={ref}
      type="button"
      aria-pressed={chosen}
      disabled={soldOut || disabled}
      onKeyDown={ignoreHeld}
      onClick={(event) => {
        takeFocus(event);
        onClick();
      }}
      className="flex min-h-56 w-full min-w-0 flex-col items-start justify-center gap-4 rounded-control border border-field px-12 py-8 text-left transition-colors enabled:hover:bg-surface-hover enabled:active:bg-surface-pressed disabled:border-line disabled:bg-surface disabled:text-muted aria-pressed:border-accent aria-pressed:bg-accent-tint aria-pressed:text-accent"
    >
      <span className="max-w-full font-semibold wrap-anywhere">{name}</span>{" "}
      {money && <span className="digits max-w-full text-small wrap-anywhere">{money}</span>}{" "}
      {soldOut && <Status tone="warning">Hết hàng</Status>}
    </button>
  );
}
