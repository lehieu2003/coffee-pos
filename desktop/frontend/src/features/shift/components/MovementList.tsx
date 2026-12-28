import { formatMoney } from "@/shared/format/money";
import { formatTime } from "@/shared/format/time";
import { type Movement, movementNames } from "../model/shift";

/** Các khoản thu, chi khác, cũ nhất trước. Không cộng tổng: xem `Breakdown`. */
export function MovementList({ movements }: { movements: Movement[] }) {
  if (movements.length === 0) return <p className="py-8 text-muted">Chưa có khoản thu, chi khác</p>;
  return (
    <ul aria-label="Thu, chi khác">
      {movements.map(({ id, kind, amount, reason, created_by, created_at }) => (
        <li key={id} className="flex min-h-48 flex-wrap items-center gap-x-12 gap-y-4 border-b border-line py-8">
          <div className="flex min-w-0 grow basis-column flex-col">
            <span className="wrap-break-word">
              <span className="font-semibold">{movementNames[kind]}</span>: <span>{reason}</span>
            </span>
            <span className="text-small wrap-break-word text-muted">
              {formatTime(created_at)}, {created_by.display_name}
            </span>
          </div>
          <span className="digits ml-auto shrink-0">{formatMoney(kind === "in" ? amount : -amount)}</span>
        </li>
      ))}
    </ul>
  );
}
