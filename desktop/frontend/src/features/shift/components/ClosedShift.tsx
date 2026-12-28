import { Primary } from "@/shared/ui/Button";
import { Header } from "@/shared/ui/Header";
import { Page } from "@/shared/ui/Page";
import type { Shift } from "../model/shift";
import { ShiftReport } from "./ShiftReport";

/** Kết quả của ca vừa chốt. Còn đó đến khi người chốt bấm "Xong", vì thu ngân không xem lại được. */
export function ClosedShift({ shift, onDone }: { shift: Shift; onDone: () => void }) {
  return (
    <Page>
      <Header title="Đã chốt ca" action={<Primary label="Xong" onClick={onDone} />} />
      <div className="min-h-0 grow overflow-y-auto @max-split:shrink-0">
        <ShiftReport shift={shift} />
      </div>
    </Page>
  );
}
