import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { type ReactNode, useRef } from "react";
import { usePanel } from "@/platform/usePanel";
import { useOpenScreen } from "@/platform/useOpenScreen";
import { useRescueFocus } from "@/shared/hooks/useRescueFocus";
import { useReturnFocus } from "@/shared/hooks/useReturnFocus";
import { Primary, Secondary } from "@/shared/ui/Button";
import { Header } from "@/shared/ui/Header";
import { LoadError } from "@/shared/ui/LoadError";
import { Loading } from "@/shared/ui/Loading";
import { Notice } from "@/shared/ui/Notice";
import { Page } from "@/shared/ui/Page";
import { Stale } from "@/shared/ui/Stale";
import { ClosedShift } from "./components/ClosedShift";
import { CountForm } from "./components/CountForm";
import { CurrentBody } from "./components/CurrentBody";
import { MovementForm } from "./components/MovementForm";
import { PendingNotice } from "./components/PendingNotice";
import { WaitingOrders } from "./components/WaitingOrders";
import type { MovementKind } from "./model/shift";
import { useShiftDesk } from "./useShiftDesk";

/** Ca chưa chốt của quán: mở, thu chi khác, đếm và chốt. */
export function Current({ tabs }: { tabs: ReactNode }) {
  const { current, work, shift, draft, counting, waiting, failure, clearFailure, send, resend, edit } = useShiftDesk();
  const { panel, open, guard: ask, close } = usePanel<{ kind: MovementKind }>();
  // Đang gửi thì không rời form, để kết quả còn chỗ hiện.
  const guard = (leave: () => void) => {
    if (!work.busy) ask(leave);
  };
  const openScreen = useOpenScreen();
  const buttons = { in: useRef<HTMLButtonElement>(null), out: useRef<HTMLButtonElement>(null) };
  const count = useRef<HTMLButtonElement>(null);
  const returnFocus = useReturnFocus<{ current: HTMLElement | null }>(
    () => true,
    (target) => (target.current ?? document.querySelector("main"))?.focus(),
  );
  useRescueFocus(!counting);
  useRescueFocus(!work.uncertain);
  useRescueFocus(!work.closed);
  useRescueFocus(shift !== null);

  if (work.closed) return <ClosedShift shift={work.closed} onDone={work.dismissClosed} />;
  if (counting && shift && draft) {
    const { id: shift_id } = shift;
    return (
      <CountForm
        shift={shift}
        draft={draft}
        onDraft={(next) => {
          clearFailure();
          edit(() => next);
        }}
        busy={work.busy}
        failure={failure?.message ?? ""}
        waiting={
          waiting.length > 0 && <WaitingOrders orders={waiting} onLookUp={openScreen("orders", "orders.read")} />
        }
        onCount={(counted_cash) => void send({ operation: "countShift", shift_id, body: { counted_cash } })}
        onBack={() => {
          clearFailure();
          edit((now) => ({ ...now, counting: false }));
          returnFocus(count);
        }}
      />
    );
  }

  const startCount = () =>
    guard(() => {
      close();
      clearFailure();
      edit((now) => ({ ...now, counting: true }));
    });
  const add = (kind: MovementKind) =>
    guard(() => {
      clearFailure();
      open({ kind });
    });
  const usable = current.loaded && work.status === "ready";
  const Count = panel ? Secondary : Primary;
  const actions = usable && shift?.status === "OPEN" && !work.uncertain && (
    <div className="flex flex-wrap justify-end gap-12">
      <Secondary label="Thu khác" onClick={() => add("in")} ref={buttons.in} />
      <Secondary label="Chi khác" onClick={() => add("out")} ref={buttons.out} />
      <Count label="Đếm két" onClick={startCount} ref={count} />
    </div>
  );
  const leave = (kind: MovementKind) => {
    close();
    returnFocus(buttons[kind]);
  };
  return (
    <Page
      detail={
        panel &&
        shift && (
          <MovementForm
            key={panel.key}
            kind={panel.kind}
            busy={work.busy}
            failure={failure?.message ?? ""}
            onSave={async (amount, reason) => {
              const { kind } = panel;
              const body = { kind, amount, reason };
              if (await send({ operation: "addCashMovement", shift_id: shift.id, body })) leave(kind);
            }}
            onClose={() => guard(() => leave(panel.kind))}
          />
        )
      }
    >
      <Header title="Ca và két tiền" action={actions} />
      {tabs}
      {work.damaged && (
        <Notice tone="warning" icon={WarningCircleIcon}>
          Dữ liệu của ca trên máy này bị hỏng, nên số đang đếm và lần gửi chưa rõ kết quả không còn. Hãy xem lại các
          khoản thu, chi và các lần đếm trước khi ghi thêm.
        </Notice>
      )}
      {work.uncertain && (
        <PendingNotice
          pending={work.uncertain}
          problem={work.problem}
          expired={work.expired}
          droppable={work.droppable}
          busy={work.busy}
          onResend={() => void resend()}
          onDrop={work.drop}
        />
      )}
      {current.failure && <LoadError message={current.failure.message} onRetry={current.retry} />}
      {!current.failure && work.status === "failed" && (
        <LoadError message="Không đọc được dữ liệu của ca trên máy này." onRetry={work.retry} />
      )}
      {!current.failure && work.status !== "failed" && !usable && <Loading />}
      {usable && (
        <CurrentBody
          shift={shift}
          note={draft?.note ?? ""}
          onNote={(note) => edit((now) => ({ ...now, note }))}
          busy={work.busy}
          locked={work.uncertain !== null}
          failure={panel ? null : failure}
          onOpen={(opening_cash) => void send({ operation: "openShift", shift_id: null, body: { opening_cash } })}
          onClose={(body) => shift && void send({ operation: "closeShift", shift_id: shift.id, body })}
          onRecount={startCount}
        />
      )}
      {current.stale && <Stale busy={current.retrying} onRetry={current.retry} />}
    </Page>
  );
}
