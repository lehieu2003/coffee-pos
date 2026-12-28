import { Status } from "@/shared/ui/Status";
import { openedText, type Shift } from "../model/shift";
import { Block } from "./Block";
import { Breakdown } from "./Breakdown";
import { MovementList } from "./MovementList";

/** Ca đang bán. Không có tổng nào ở đây, để người đếm két không biết trước số đáng có. */
export function OpenShift({ shift }: { shift: Shift }) {
  return (
    <div
      className="-outline-offset-2 flex min-h-0 w-full max-w-list flex-col gap-24 overflow-y-auto @max-split:shrink-0"
      role="group"
      aria-label="Ca đang bán"
      // oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- Để bàn phím cuộn được.
      tabIndex={0}
    >
      <div className="flex flex-wrap items-center gap-12">
        <Status tone="success">Đang bán</Status>
        <span className="min-w-0 wrap-break-word text-muted">{openedText(shift)}</span>
      </div>
      <Breakdown shift={shift} />
      <Block title="Thu, chi khác">
        <MovementList movements={shift.movements} />
      </Block>
    </div>
  );
}
