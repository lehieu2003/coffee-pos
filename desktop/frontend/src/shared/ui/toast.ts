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

export const currentToasts = (): Toast[] => toasts;

export function subscribeToasts(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}
