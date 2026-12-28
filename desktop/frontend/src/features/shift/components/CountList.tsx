import { formatMoney } from "@/shared/format/money";
import { formatTime } from "@/shared/format/time";
import { Status } from "@/shared/ui/Status";
import { countRows, describeDifference, type Shift } from "../model/shift";

/** Mọi lần đếm của ca, kèm chênh lệch của từng lần, cho người chốt và người xem lại. */
export function CountList({ shift }: { shift: Shift }) {
  return (
    <ol aria-label="Các lần đếm">
      {countRows(shift).map(({ id, number, counted, by, at, difference }) => {
        const said = difference === null ? null : describeDifference(difference);
        return (
          <li key={id} className="flex min-h-48 flex-wrap items-center gap-x-12 gap-y-4 border-b border-line py-8">
            <div className="flex min-w-0 grow basis-column flex-col">
              <span className="font-semibold">Lần {number}</span>
              <span className="text-small wrap-break-word text-muted">
                {formatTime(at)}, {by}
              </span>
            </div>
            <div className="ml-auto flex shrink-0 flex-col items-end gap-4">
              <span className="digits">{formatMoney(counted)}</span>
              {said && <Status tone={said.tone}>{said.text}</Status>}
            </div>
          </li>
        );
      })}
    </ol>
  );
}
