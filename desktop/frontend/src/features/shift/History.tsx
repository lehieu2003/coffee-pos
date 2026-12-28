import { type ReactNode, useRef } from "react";
import { usePanel } from "@/platform/usePanel";
import { useReturnFocus } from "@/shared/hooks/useReturnFocus";
import { Secondary } from "@/shared/ui/Button";
import { Detail } from "@/shared/ui/Detail";
import { Empty } from "@/shared/ui/Empty";
import { Header } from "@/shared/ui/Header";
import { LoadError } from "@/shared/ui/LoadError";
import { Loading } from "@/shared/ui/Loading";
import { Page } from "@/shared/ui/Page";
import { Stale } from "@/shared/ui/Stale";
import type { TableHandle } from "@/shared/ui/Table";
import { useHistory } from "./api/useHistory";
import { HistoryTable } from "./components/HistoryTable";
import { ShiftReport } from "./components/ShiftReport";
import { type Shift, shiftTitle } from "./model/shift";

/** Lịch sử ca, để quản lý xem ca nào thiếu tiền và két đã được đếm mấy lần. */
export function History({ tabs }: { tabs: ReactNode }) {
  const history = useHistory();
  const { shifts } = history;
  const { panel, open, close } = usePanel<{ shift: Shift }>();
  // Ca có thể vừa được đọc lại.
  const shown = panel && (shifts?.find(({ id }) => id === panel.shift.id) ?? panel.shift);
  const table = useRef<TableHandle>(null);
  const returnFocus = useReturnFocus<string>(
    () => true,
    (row) => table.current?.focus(row),
  );
  return (
    <Page
      detail={
        shown && (
          <Detail
            title={shiftTitle(shown)}
            onClose={() => {
              close();
              returnFocus(shown.id);
            }}
          >
            <ShiftReport shift={shown} />
          </Detail>
        )
      }
    >
      <Header title="Ca và két tiền" />
      {tabs}
      {history.failure && <LoadError message={history.failure.message} onRetry={history.retry} />}
      {!shifts && !history.failure && <Loading />}
      {shifts?.length === 0 && <Empty text="Chưa có ca nào" />}
      {shifts && shifts.length > 0 && (
        <HistoryTable ref={table} shifts={shifts} selected={shown?.id ?? null} onSelect={(shift) => open({ shift })} />
      )}
      {history.more && (
        <div className="shrink-0">
          <Secondary label="Xem ca cũ hơn" busy={history.growing} busyLabel="Đang tải…" onClick={history.grow} />
        </div>
      )}
      {history.stale && <Stale busy={history.retrying} onRetry={history.retry} />}
    </Page>
  );
}
