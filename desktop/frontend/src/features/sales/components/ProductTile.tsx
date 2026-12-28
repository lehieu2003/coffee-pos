import { memo } from "react";
import { priceRange } from "@/features/menu";
import { ignoreHeld, takeFocus } from "@/shared/ui/press";
import { Status } from "@/shared/ui/Status";
import type { Item } from "../model/catalog";

interface ProductTileProps {
  item: Item;
  /** Số lượng đang có trong đơn. */
  count: number;
  tabIndex: number;
  onPick: (item: Item) => void;
  /** Ô này vừa nhận focus. */
  onVisit: (id: string) => void;
}

/** Một ô món. Bấm là thêm vào đơn, hoặc mở khung chọn khi món phải hỏi khách. */
export const ProductTile = memo(function ProductTile(props: ProductTileProps) {
  const { item, count, tabIndex, onPick, onVisit } = props;
  const { product, code } = item;
  return (
    <button
      type="button"
      disabled={product.sold_out}
      tabIndex={tabIndex}
      onFocus={() => onVisit(product.id)}
      onKeyDown={ignoreHeld}
      onClick={(event) => {
        takeFocus(event);
        onPick(item);
      }}
      className={`relative flex min-h-64 w-full min-w-0 flex-col justify-between gap-8 rounded-control border p-12 text-left transition-colors disabled:bg-surface disabled:text-muted ${count > 0 ? "border-accent bg-accent-tint" : "border-line bg-page enabled:hover:bg-surface-hover enabled:active:bg-surface-pressed"}`}
    >
      <span className="font-semibold wrap-anywhere">{product.name}</span>{" "}
      <span className="flex w-full flex-wrap items-center justify-between gap-x-8">
        <span className="digits min-w-0 wrap-anywhere">{priceRange(product)}</span>{" "}
        {product.sold_out ? (
          <Status tone="warning">Hết hàng</Status>
        ) : (
          <span className="min-w-0 text-small text-muted wrap-anywhere">{code}</span>
        )}
      </span>{" "}
      {/* Nằm ngoài dòng chữ, để số hiện ra không làm ô món đổi cỡ dưới ngón tay. */}
      {count > 0 && (
        <span className="digits absolute -top-8 -right-8 flex h-24 min-w-24 items-center justify-center rounded-round bg-accent px-8 text-small font-semibold text-on-accent">
          {count} <span className="sr-only">trong đơn</span>
        </span>
      )}
    </button>
  );
});
