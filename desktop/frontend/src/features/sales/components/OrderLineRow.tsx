import { MinusIcon } from "@phosphor-icons/react/dist/csr/Minus";
import { PlusIcon } from "@phosphor-icons/react/dist/csr/Plus";
import { TrashIcon } from "@phosphor-icons/react/dist/csr/Trash";
import { formatMoney } from "@/shared/format/money";
import { IconButton } from "@/shared/ui/IconButton";
import { ignoreHeld, takeFocus } from "@/shared/ui/press";
import { Status } from "@/shared/ui/Status";
import { maxQuantity } from "../model/choice";
import type { OrderLine } from "../model/orderLines";

export interface LineActions {
  onEdit: (id: string) => void;
  onQuantity: (id: string, quantity: number) => void;
  onRemove: (id: string) => void;
}

interface OrderLineRowProps extends LineActions {
  row: OrderLine;
  /** Giỏ đang khóa. */
  locked: boolean;
}

/** Một dòng của đơn. Bấm vào tên để sửa; món không còn bán thì chỉ bỏ được. */
export function OrderLineRow({ row, locked, onEdit, onQuantity, onRemove }: OrderLineRowProps) {
  const { line, name, problem, price } = row;
  const { id, quantity, modifiers, note } = line;
  const gone = problem?.fix === "remove";
  const last = quantity === 1 || gone;
  return (
    <>
      <button
        type="button"
        disabled={locked || gone}
        onKeyDown={ignoreHeld}
        onClick={(event) => {
          takeFocus(event);
          onEdit(id);
        }}
        className="flex min-h-44 min-w-0 grow basis-0 flex-col items-start gap-4 rounded-control p-4 text-left transition-colors enabled:hover:bg-surface-hover enabled:active:bg-surface-pressed"
      >
        <span className="sr-only">{problem ? "Chọn lại" : "Sửa"}</span>{" "}
        <span className="max-w-full font-semibold wrap-anywhere">{name}</span>{" "}
        {modifiers.length > 0 && (
          <span className="max-w-full text-small text-muted wrap-anywhere">
            {modifiers.map((m) => m.name).join(", ")}
          </span>
        )}{" "}
        {note && <span className="max-w-full text-small wrap-anywhere italic">{note}</span>}{" "}
        {problem && <Status tone="danger">{problem.text}</Status>}{" "}
        {price?.before !== undefined && (
          <Status tone="warning">Giá vừa đổi, trước là {formatMoney(price.before)}</Status>
        )}
      </button>
      <div className="flex shrink-0 flex-col items-end pt-4">
        <span className="digits min-h-24">{price && formatMoney(price.total)}</span>
        <div className="flex items-center">
          <IconButton
            icon={last ? TrashIcon : MinusIcon}
            label={last ? `Bỏ ${name}` : `Bớt một ${name}`}
            disabled={locked}
            onClick={() => (last ? onRemove(id) : onQuantity(id, quantity - 1))}
          />
          <span className="digits min-w-24 text-center font-semibold">{quantity}</span>
          <IconButton
            icon={PlusIcon}
            label={`Thêm một ${name}`}
            disabled={locked || gone || quantity >= maxQuantity}
            onClick={() => onQuantity(id, quantity + 1)}
          />
        </div>
      </div>
    </>
  );
}
