import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { formatMoney } from "@/shared/format/money";
import { Primary, Secondary } from "@/shared/ui/Button";
import { Glyph } from "@/shared/ui/Glyph";
import type { Lock } from "../model/collectLock";

export interface CollectBarProps {
  /** Tổng của đúng đơn đang thấy, null khi chưa có. */
  total: number | null;
  /** Lý do chưa thu tiền được, null khi thu được. */
  lock: Lock | null;
  /** Lý do server chưa báo giá được. */
  failure: string;
  retrying: boolean;
  onRetry: () => void;
  onCollect: () => void;
  /** Mở hộp lưu chờ; không nêu khi đơn không cất được. */
  onHold?: () => void;
  /** Mở màn Ca; không nêu khi app không có màn đó. */
  onOpenShift?: () => void;
}

/** Những lý do tự hết sau giây lát, hoặc đã rõ, nên không cần báo như một vấn đề. */
const calm = new Set<string>(["quoting", "empty", "loading_shift"]);

/** Cuối đơn, luôn nhìn thấy: tổng, lý do chưa thu được tiền, "Lưu chờ" và nút thu tiền. */
export function CollectBar(props: CollectBarProps) {
  const { total, lock, failure, retrying, onRetry, onCollect, onHold, onOpenShift } = props;
  const noShift = lock?.code === "no_shift" || lock?.code === "counting";
  const failed = lock?.code === "quote_failed";
  return (
    <div className="flex shrink-0 flex-col gap-8 border-t border-line px-16 py-12">
      <div className="flex min-h-44 flex-wrap items-center justify-between gap-x-12">
        <span className="text-heading font-semibold">Tổng</span>
        <output aria-label="Tổng tiền" className="digits text-total font-bold">
          {total !== null && formatMoney(total)}
        </output>
      </div>
      {/* Giữ chỗ cho một dòng, để nút thu tiền không nhảy mỗi khi đơn đổi. */}
      <div className={`flex min-h-24 items-center gap-8 ${calm.has(lock?.code ?? "") ? "text-muted" : "text-warning"}`}>
        {lock && !calm.has(lock.code) && <Glyph icon={WarningCircleIcon} />}
        <p role="status" aria-label="Lý do chưa thu được tiền" className="min-w-0 grow wrap-break-word">
          {lock && (failed && failure ? `${lock.text}. ${failure}` : lock.text)}
        </p>
      </div>
      {noShift && onOpenShift && <Secondary label="Đến màn Ca" wide onClick={onOpenShift} />}
      {failed && <Secondary label="Tính lại" busy={retrying} busyLabel="Đang tính…" wide onClick={onRetry} />}
      <div className="flex gap-12">
        <Secondary label="Lưu chờ" large disabled={!onHold} onClick={onHold} />
        <div className="min-w-0 grow">
          <Primary label="Thu tiền (F9)" large wide disabled={lock !== null} onClick={onCollect} />
        </div>
      </div>
    </div>
  );
}
