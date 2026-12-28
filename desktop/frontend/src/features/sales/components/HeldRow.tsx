import { TrashIcon } from "@phosphor-icons/react/dist/csr/Trash";
import { formatTime } from "@/shared/format/time";
import { IconButton } from "@/shared/ui/IconButton";
import { ignoreHeld, takeFocus } from "@/shared/ui/press";
import type { HeldCart } from "../cart";
import { countItems } from "../model/orderLines";

interface HeldRowProps {
  held: HeldCart;
  onResume: () => void;
  onDrop: () => void;
}

/** Một đơn lưu chờ: giờ, số món, ghi chú và các món. Bấm để lấy lại. */
export function HeldRow({ held, onResume, onDrop }: HeldRowProps) {
  const time = formatTime(held.at);
  return (
    <>
      <button
        type="button"
        onKeyDown={ignoreHeld}
        onClick={(event) => {
          takeFocus(event);
          onResume();
        }}
        className="flex min-h-56 min-w-0 grow basis-0 flex-col items-start gap-4 rounded-control border border-field px-12 py-8 text-left transition-colors hover:bg-surface-hover active:bg-surface-pressed"
      >
        <span className="sr-only">Lấy lại đơn</span>{" "}
        <span className="flex w-full flex-wrap justify-between gap-x-12 font-semibold">
          <span className="digits">{time}</span> <span>{countItems(held.lines)} món</span>
        </span>{" "}
        {held.note && <span className="max-w-full wrap-anywhere">{held.note}</span>}{" "}
        <span className="max-w-full text-small text-muted wrap-anywhere">
          {held.lines.map((l) => `${l.quantity} ${l.product_name}`).join(", ")}
        </span>
      </button>
      <IconButton icon={TrashIcon} label={`Xóa đơn lưu chờ lúc ${time}`} onClick={onDrop} />
    </>
  );
}
