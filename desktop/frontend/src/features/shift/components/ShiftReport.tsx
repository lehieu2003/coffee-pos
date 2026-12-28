import type { ReactNode } from "react";
import type { Shift } from "../model/shift";
import { closedText, openedText } from "../model/shift";
import { Block } from "./Block";
import { Breakdown } from "./Breakdown";
import { CountList } from "./CountList";
import { MovementList } from "./MovementList";

/** Toàn bộ một ca. Chỗ rộng thì hai cột. `children` đứng sau các lần đếm, như ô ghi chú lúc chốt. */
export function ShiftReport({ shift, children }: { shift: Shift; children?: ReactNode }) {
  return (
    // Không có ô nào bên trong thì chính báo cáo nhận focus, để bàn phím cuộn được.
    <div
      className="@container w-full -outline-offset-2"
      role="group"
      aria-label="Báo cáo ca"
      // oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex
      tabIndex={children ? undefined : 0}
    >
      <div className="grid grid-cols-1 gap-24 @narrow:grid-cols-2">
        <div className="flex min-w-0 flex-col gap-24">
          <Breakdown shift={shift} />
          <p className="text-small wrap-break-word text-muted">
            {[openedText(shift), closedText(shift)].filter(Boolean).join(". ")}
          </p>
        </div>
        <div className="flex min-w-0 flex-col gap-24">
          {shift.counts.length > 0 && (
            <Block title="Các lần đếm">
              <CountList shift={shift} />
            </Block>
          )}
          {shift.note && (
            <Block title="Ghi chú">
              <p className="wrap-break-word whitespace-pre-wrap">{shift.note}</p>
            </Block>
          )}
          {children}
          <Block title="Thu, chi khác">
            <MovementList movements={shift.movements} />
          </Block>
        </div>
      </div>
    </div>
  );
}
