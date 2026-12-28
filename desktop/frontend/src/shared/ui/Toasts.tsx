import { useSyncExternalStore } from "react";
import { currentToasts, subscribeToasts } from "./toast";

/**
 * Chỗ hiện lời báo của cửa sổ, do `Shell` đặt: giữa mép trên, vì mép dưới có "Lưu" và "Thử lại". Khung chi tiết đang mở
 * thì lời báo nằm ở tiêu đề của khung, bên trái nút "Đóng", để không che nút thêm.
 */
export function Toasts() {
  const shown = useSyncExternalStore(subscribeToasts, currentToasts);
  return (
    <div
      role="status"
      aria-live="polite"
      className="toasts pointer-events-none fixed z-toast flex flex-col items-center gap-8"
    >
      {shown.map((t) => (
        <div
          key={t.id}
          className={`appear rounded-control px-16 py-8 shadow-float ${t.error ? "bg-danger text-on-danger" : "bg-inverse text-on-inverse"}`}
        >
          <p className="font-semibold">{t.title}</p>
          {t.description && <p>{t.description}</p>}
        </div>
      ))}
    </div>
  );
}
