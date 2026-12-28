import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { Secondary } from "./Button";
import { Notice } from "./Notice";

/**
 * Lời báo dưới danh sách khi lần tải lại gần nhất bị lỗi. `busy` là true từ lúc người dùng bấm nút đến khi tải xong; lần
 * tự tải lại thì không bật nó.
 */
export function Stale({ busy, onRetry }: { busy: boolean; onRetry: () => void }) {
  return (
    <div className="flex w-full shrink-0 items-center gap-12">
      <Notice tone="warning" icon={WarningCircleIcon}>
        Chưa tải lại được danh sách. Thông tin có thể đã cũ.
      </Notice>
      <Secondary label="Thử lại" busy={busy} busyLabel="Đang tải…" onClick={onRetry} />
    </div>
  );
}
