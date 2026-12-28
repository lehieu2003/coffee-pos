import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import type { Icon } from "@phosphor-icons/react/dist/lib/types";
import { type ReactNode, useEffect, useState } from "react";
import { Glyph, Secondary } from "./button";

/** Ý nghĩa của một nhãn trạng thái hoặc lời báo. */
export type Tone = "neutral" | "success" | "warning" | "danger";

const tones: Record<Tone, string> = {
  neutral: "bg-surface text-muted",
  success: "bg-success-tint text-success",
  warning: "bg-warning-tint text-warning",
  danger: "bg-danger-tint text-danger",
};

const centered = "flex w-full grow flex-col items-center justify-center gap-16 p-24 text-center";

/** Nhãn trạng thái trong bảng và form, như "Hết hàng". Thấp và không có viền để không giống nút. */
export function Status({ tone, children }: { tone: Tone; children: ReactNode }) {
  return (
    <span className={`inline-block rounded-control px-8 py-4 text-small font-medium ${tones[tone]}`}>{children}</span>
  );
}

interface NoticeProps {
  tone: Tone;
  icon: Icon | null;
  /** Lỗi vừa xảy ra, đọc ngay cho người dùng trình đọc màn hình. */
  alert?: boolean;
  children: ReactNode;
}

/** Một dòng báo tình trạng kèm biểu tượng, chiếm hết bề ngang. */
export function Notice({ tone, icon, alert, children }: NoticeProps) {
  return (
    <div
      role={alert ? "alert" : "status"}
      className={`flex min-h-44 w-full items-center gap-8 rounded-control p-8 font-medium ${tones[tone]}`}
    >
      {icon && <Glyph icon={icon} />}
      <span className="min-w-0 grow wrap-break-word">{children}</span>
    </div>
  );
}

/** Trạng thái trống: một câu, ví dụ nên thêm gì nếu cần, và một nút. Không có nút khi người dùng không có quyền thêm. */
export function Empty({ text, example, action }: { text: string; example?: string; action?: ReactNode }) {
  return (
    <div className={centered}>
      <p className="text-muted">{text}</p>
      {example && <p className="text-small text-muted">{example}</p>}
      {action}
    </div>
  );
}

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

/** Giữ chỗ cho nội dung đang tải, và chỉ báo "Đang tải" sau 300 ms để việc nhanh không làm màn hình nhấp nháy. */
export function Loading() {
  const [late, setLate] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setLate(true), 300);
    return () => clearTimeout(timer);
  }, []);
  return (
    <div role="status" className={centered}>
      {late && (
        <>
          <span className="spinner" />
          <span className="sr-only">Đang tải</span>
        </>
      )}
    </div>
  );
}
