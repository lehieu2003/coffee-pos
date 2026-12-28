import { Stale } from "@/shared/ui/Stale";

interface ListFooterProps {
  /** Số món đang hiện; 0 thì không nói gì. */
  count: number;
  stale: boolean;
  retrying: boolean;
  onRetry: () => void;
}

/** Số món, hoặc lời báo dữ liệu cũ. Luôn giữ sẵn một dòng, để lời báo không xô nội dung. */
export function ListFooter({ count, stale, retrying, onRetry }: ListFooterProps) {
  return (
    <div className="flex min-h-44 w-full shrink-0 items-center">
      {stale ? (
        <Stale busy={retrying} onRetry={onRetry} />
      ) : (
        count > 0 && (
          <p role="status" className="text-small text-muted">
            {count} món
          </p>
        )
      )}
    </div>
  );
}
