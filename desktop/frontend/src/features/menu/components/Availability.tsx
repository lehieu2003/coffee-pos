import { Status } from "@/shared/ui/Feedback";
import { Switch } from "@/shared/ui/Switch";
import { useSession } from "@/platform/session";
import type { Stock, Stocked } from "../api/useMenu";

interface AvailabilityProps {
  kind: "products" | "modifiers";
  item: Stocked;
  stock: Stock;
  tabIndex?: number;
}

/** Công tắc hết hàng của một món hoặc tùy chọn, hoặc chỉ là nhãn khi người dùng không được đổi. */
export function Availability({ kind, item, stock, tabIndex }: AvailabilityProps) {
  const { can } = useSession();
  const soldOut = stock.isSoldOut(item);
  return (
    <div className="flex min-h-44 items-center gap-8">
      {can("menu.availability") && (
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
