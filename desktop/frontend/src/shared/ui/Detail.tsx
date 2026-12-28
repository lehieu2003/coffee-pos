import { XIcon } from "@phosphor-icons/react/dist/csr/X";
import { type ReactNode, useEffect, useEffectEvent, useId } from "react";
import { IconButton } from "./IconButton";

interface DetailProps {
  title: string;
  onClose: () => void;
  /** Luôn nhìn thấy: lời báo chung của form, rồi `Buttons`. */
  footer?: ReactNode;
  children: ReactNode;
}

/**
 * Khung chi tiết bên phải danh sách; nội dung cuộn dọc. Esc là "Đóng", khi không có hộp thoại nào và ô đang có focus
 * không dùng phím đó.
 */
export function Detail({ title, onClose, footer, children }: DetailProps) {
  const id = useId();
  const escape = useEffectEvent((event: KeyboardEvent) => {
    // Hộp thoại và danh sách chọn chặn Esc của chúng. Phím đang giữ thì đã làm việc của nó.
    if (event.key === "Escape" && !event.defaultPrevented && !event.repeat) onClose();
  });
  useEffect(() => {
    const listen = (event: KeyboardEvent) => escape(event);
    document.addEventListener("keydown", listen);
    return () => document.removeEventListener("keydown", listen);
  }, []);
  return (
    <section
      data-detail
      aria-labelledby={id}
      className="flex h-full w-detail max-w-full shrink-0 flex-col border-l border-line bg-page @max-split:w-full @max-split:overflow-y-auto"
    >
      <div className="flex shrink-0 items-center gap-8 py-12 pr-12 pl-24">
        <h2 id={id} className="min-w-0 grow text-heading font-semibold wrap-break-word">
          {title}
        </h2>
        <IconButton icon={XIcon} label="Đóng" onClick={onClose} />
      </div>
      {/* Khung hẹp thì cả khung cuộn: chữ to làm tiêu đề và hàng nút chiếm gần hết cửa sổ thấp. */}
      <div className="flex min-h-0 grow flex-col gap-16 overflow-y-auto px-24 pt-4 pb-24 @max-split:shrink-0 @max-split:overflow-visible">
        {children}
      </div>
      {footer && (
        <div className="flex shrink-0 flex-col items-end gap-12 border-t border-line px-24 py-16">{footer}</div>
      )}
    </section>
  );
}
