import { useSyncExternalStore } from "react";

interface Toast {
  id: number;
  title: string;
  description?: string;
  error: boolean;
}

const shortTime = 4000;
/** Lỗi của việc không có form, như công tắc "Hết hàng", và lời báo có thêm một câu cần đủ thời gian để đọc. */
const longTime = 8000;

let toasts: Toast[] = [];
let last = 0;
const timers = new Set<ReturnType<typeof setTimeout>>();
const listeners = new Set<() => void>();

function replace(next: Toast[]): void {
  toasts = next;
  for (const listener of [...listeners]) listener();
}

/** Hiện một lời báo ngắn ở mép trên. Không lấy focus và không có nút; cần nút thì đặt `Notice` trong màn hình. */
export function toast(title: string, options: { description?: string; error?: boolean } = {}): void {
  const { description, error = false } = options;
  const id = ++last;
  replace([...toasts, { id, title, description, error }]);
  const timer = setTimeout(
    () => {
      timers.delete(timer);
      replace(toasts.filter((t) => t.id !== id));
    },
    error || description ? longTime : shortTime,
  );
  timers.add(timer);
}

/** Bỏ mọi lời báo, như khi người khác đăng nhập. */
export function resetToasts(): void {
  for (const timer of timers) clearTimeout(timer);
  timers.clear();
  replace([]);
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/**
 * Chỗ hiện lời báo của cửa sổ, do `Shell` đặt: giữa mép trên, vì mép dưới có "Lưu" và "Thử lại". Khung chi tiết đang mở
 * thì lời báo nằm ở tiêu đề của khung, bên trái nút "Đóng", để không che nút thêm.
 */
export function Toasts() {
  const shown = useSyncExternalStore(subscribe, () => toasts);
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
