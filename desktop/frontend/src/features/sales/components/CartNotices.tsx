import { LockIcon } from "@phosphor-icons/react/dist/csr/Lock";
import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { Secondary } from "@/shared/ui/Button";
import { Notice } from "@/shared/ui/Notice";
import type { Cart } from "../cart";

interface CartNoticesProps {
  cart: Pick<Cart, "damaged" | "unsaved" | "locked" | "confirmDamaged" | "retry">;
  /** Mở màn tra cứu đơn; không nêu khi app không có màn đó. */
  onLookUp?: () => void;
}

/** Những điều thu ngân phải biết về giỏ trước khi làm tiếp. */
export function CartNotices({ cart, onLookUp }: CartNoticesProps) {
  const { damaged, unsaved, locked } = cart;
  if (!damaged && !unsaved && !locked) return null;
  return (
    <div className="flex shrink-0 flex-col gap-8 px-16 pb-8">
      {locked && (
        <Notice tone="warning" icon={LockIcon}>
          {locked === "pending"
            ? "Không sửa được đơn này đến khi biết đã thu tiền hay chưa."
            : "Không sửa được đơn này khi đang chờ thanh toán."}
        </Notice>
      )}
      {damaged && (
        <>
          <Notice tone="danger" icon={WarningCircleIcon} alert>
            Dữ liệu giỏ hàng trên máy bị hỏng nên đơn cũ đã mất. Tra cứu các đơn gần đây trước khi thu lại tiền của
            khách.
          </Notice>
          <div className="flex flex-wrap gap-8">
            {onLookUp && <Secondary label="Xem đơn hàng" onClick={onLookUp} />}
            <Secondary label="Đã kiểm tra" onClick={cart.confirmDamaged} />
          </div>
        </>
      )}
      {unsaved && (
        <>
          <Notice tone="danger" icon={WarningCircleIcon} alert>
            Chưa ghi được đơn này xuống máy. Tắt app lúc này sẽ mất đơn. Hãy kiểm tra dung lượng ổ đĩa.
          </Notice>
          <Secondary label="Ghi lại" wide onClick={cart.retry} />
        </>
      )}
    </div>
  );
}
