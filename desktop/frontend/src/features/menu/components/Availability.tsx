import { Status } from "@/shared/ui/Status";
import { Switch } from "@/shared/ui/Switch";
import type { Stock, Stocked } from "../api/useStock";

interface AvailabilityProps {
  kind: "products" | "modifiers";
  item: Stocked;
  stock: Stock;
  tabIndex?: number;
}

/** Công tắc hết hàng của một món hoặc tùy chọn, hoặc chỉ là nhãn khi người dùng không được đổi. */
export function Availability({ kind, item, stock, tabIndex }: AvailabilityProps) {
  const soldOut = stock.isSoldOut(item);
  return (
    <div className="flex min-h-44 items-center gap-8">
      {stock.canChange && (
        <Switch
          label={`Hết hàng: ${item.name}`}
          checked={soldOut}
          onChange={(want) => void stock.setSoldOut(kind, item, want)}
          tabIndex={tabIndex}
        />
      )}
      {soldOut && <Status tone="warning">Hết hàng</Status>}
    </div>
  );
}
