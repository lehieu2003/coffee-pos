import type { ReactNode } from "react";
import { centered } from "./centered";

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
