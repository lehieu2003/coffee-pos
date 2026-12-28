import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import type { Schemas } from "@/platform/api";
import { formatMoney } from "@/shared/format/money";
import { formatTime } from "@/shared/format/time";
import { Secondary } from "@/shared/ui/Button";
import { Notice } from "@/shared/ui/Notice";

interface WaitingOrdersProps {
  orders: Schemas["Order"][];
  /** Mở màn Đơn hàng; không nêu khi app chưa có màn đó. */
  onLookUp?: () => void;
}

/** Các đơn phải thu tiền hoặc hủy trước khi đếm két. */
export function WaitingOrders({ orders, onLookUp }: WaitingOrdersProps) {
  return (
    <div className="flex w-full shrink-0 flex-col gap-8">
      <div className="flex flex-wrap items-center gap-12">
        <div className="min-w-0 grow basis-0">
          <Notice tone="warning" icon={WarningCircleIcon}>
            Còn đơn chờ thanh toán. Thu tiền hoặc hủy rồi mới đếm két được.
          </Notice>
        </div>
        {onLookUp && <Secondary label="Đến màn Đơn hàng" onClick={onLookUp} />}
      </div>
      <ul aria-label="Đơn chờ thanh toán">
        {orders.map(({ id, number, total, created_at, created_by }) => (
          <li key={id} className="flex min-h-44 flex-wrap items-center gap-x-12 gap-y-4 border-b border-line">
            <span className="font-semibold">Đơn {number}</span>
            <span className="min-w-0 grow basis-column wrap-break-word text-muted">
              {formatTime(created_at)}, {created_by.display_name}
            </span>
            <span className="digits ml-auto">{formatMoney(total)}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}
