import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { Secondary } from "./Button";
import { Glyph } from "./Glyph";
import { centered } from "./centered";

interface LoadErrorProps {
  message: string;
  onRetry: () => void;
  retryLabel?: string;
}

/** Lỗi tải lần đầu, kèm "Thử lại". Đã có dữ liệu cũ thì giữ dữ liệu đó và dùng `Stale`. */
export function LoadError({ message, onRetry, retryLabel = "Thử lại" }: LoadErrorProps) {
  return (
    <div className={centered}>
      <div role="alert" className="flex max-w-message items-center gap-8 text-left text-danger">
        <Glyph icon={WarningCircleIcon} />
        <p className="min-w-0 wrap-break-word">{message}</p>
      </div>
      <Secondary label={retryLabel} onClick={onRetry} />
    </div>
  );
}
