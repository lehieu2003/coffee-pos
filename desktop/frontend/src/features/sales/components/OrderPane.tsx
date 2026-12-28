import { TrashIcon } from "@phosphor-icons/react/dist/csr/Trash";
import { useState } from "react";
import { Secondary } from "@/shared/ui/Button";
import { Confirm } from "@/shared/ui/Confirm";
import { IconButton } from "@/shared/ui/IconButton";
import { LoadError } from "@/shared/ui/LoadError";
import { Loading } from "@/shared/ui/Loading";
import type { Cart } from "../cart";
import { countItems, type OrderLine } from "../model/orderLines";
import { CartNotices } from "./CartNotices";
import { CollectBar, type CollectBarProps } from "./CollectBar";
import { HoldDialog } from "./HoldDialog";
import { OrderLines } from "./OrderLines";

interface OrderPaneProps extends Omit<CollectBarProps, "onHold"> {
  cart: Cart;
  rows: OrderLine[];
  onEdit: (id: string) => void;
  onShowHeld: () => void;
  onLookUp?: () => void;
  /** Báo một việc với giỏ bị từ chối. */
  onRefused: (message: string) => void;
}

/** Đơn đang nhập: các dòng ở giữa, tổng và nút thu tiền luôn thấy ở cuối. */
export function OrderPane({ cart, rows, onEdit, onShowHeld, onLookUp, onRefused, ...collect }: OrderPaneProps) {
  const [asking, setAsking] = useState<"hold" | "clear" | null>(null);
  const { status, held, locked } = cart;
  const editable = status === "ready" && locked === null && rows.length > 0;
  const tell = (refused: { message: string } | null) => refused && onRefused(refused.message);
  return (
    <section aria-labelledby="order-title" className="flex h-full w-full flex-col @max-split:h-auto">
      <div className="flex shrink-0 flex-wrap items-center gap-8 py-12 pr-12 pl-16">
        <h2 id="order-title" className="grow text-heading font-semibold">
          Đơn mới
        </h2>
        <Secondary label={`Đã lưu (${held.length})`} disabled={held.length === 0} onClick={onShowHeld} />
        <IconButton icon={TrashIcon} label="Xóa đơn" disabled={!editable} onClick={() => setAsking("clear")} />
      </div>
      <CartNotices cart={cart} onLookUp={onLookUp} />
      {status === "loading" && <Loading />}
      {status === "failed" && (
        <LoadError message="Không đọc được giỏ hàng trên máy này." onRetry={cart.retry} retryLabel="Đọc lại" />
      )}
      {status === "ready" && (
        <OrderLines
          rows={rows}
          locked={locked !== null}
          onEdit={onEdit}
          onQuantity={(id, quantity) => tell(cart.setQuantity(id, quantity))}
          onRemove={(id) => tell(cart.remove(id))}
        />
      )}
      <CollectBar {...collect} onHold={editable ? () => setAsking("hold") : undefined} />
      {asking === "hold" && (
        <HoldDialog
          note={cart.note}
          onHold={(note) => cart.hold(note)?.message ?? ""}
          onClose={() => setAsking(null)}
        />
      )}
      <Confirm
        open={asking === "clear"}
        title={`Xóa ${countItems(cart.lines)} món trong đơn?`}
        message="Đơn này chưa thu tiền và sẽ mất."
        action="Xóa hết món"
        dangerous
        onConfirm={() => {
          setAsking(null);
          tell(cart.clear());
        }}
        onCancel={() => setAsking(null)}
      />
    </section>
  );
}
