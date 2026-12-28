import { toast } from "@/shared/ui/toast";
import type { Cart } from "../cart";
import type { Catalog, Item } from "../model/catalog";
import { HeldList } from "./HeldList";
import { PickFrame } from "./PickFrame";

/** Khung đang che đơn: chọn món `item`, có thể là để sửa dòng `line`, hoặc các đơn lưu chờ. */
export type Panel = { kind: "pick"; item: Item; line: string | null } | { kind: "held" };

interface SidePanelProps {
  panel: Panel;
  catalog: Catalog | null;
  cart: Cart;
  /** Báo một việc với giỏ bị từ chối. */
  onRefused: (message: string) => void;
  onClose: () => void;
}

/** Khung che đơn, nối việc của nó với giỏ. */
export function SidePanel({ panel, catalog, cart, onRefused, onClose }: SidePanelProps) {
  const { lines } = cart;
  if (panel.kind === "held") {
    return (
      <HeldList
        held={cart.held}
        onResume={(id) => {
          const swapped = lines.length > 0;
          const refused = cart.resume(id);
          if (refused) return onRefused(refused.message);
          if (swapped) toast("Đơn đang nhập đã được lưu chờ");
          onClose();
        }}
        onDrop={(id) => {
          const refused = cart.dropHeld(id);
          if (refused) onRefused(refused.message);
        }}
        onClose={onClose}
      />
    );
  }
  const { product } = panel.item;
  // Menu có thể đổi trong lúc chọn, nên luôn dùng món mới nhất.
  const latest = catalog?.items.get(product.id);
  const line = lines.find((l) => l.id === panel.line);
  const gone = !latest ? "vừa ngừng bán" : latest.product.sold_out ? "vừa hết hàng" : "";
  return (
    <PickFrame
      key={panel.line ?? product.id}
      item={latest ?? panel.item}
      gone={gone && `${product.name} ${gone}`}
      line={line}
      onSave={(item) => {
        const refused = line ? cart.replace(line.id, item) : cart.add(item);
        if (!refused) onClose();
        return refused?.message ?? "";
      }}
      onRemove={
        line
          ? () => {
              const refused = cart.remove(line.id);
              if (refused) onRefused(refused.message);
              else onClose();
            }
          : undefined
      }
      onClose={onClose}
    />
  );
}
