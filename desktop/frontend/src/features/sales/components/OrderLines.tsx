import { type RefObject, useEffect, useImperativeHandle, useRef } from "react";
import { Empty } from "@/shared/ui/Empty";
import type { OrderLine } from "../model/orderLines";
import { type LineActions, OrderLineRow } from "./OrderLineRow";
import { RemovedRow } from "./RemovedRow";
import { useRepeatGuard } from "./useRepeatGuard";

export interface OrderLinesHandle {
  /** Cuộn đến dòng này và đưa bàn phím vào đó. */
  show: (id: string) => void;
}

interface OrderLinesProps extends LineActions {
  rows: OrderLine[];
  locked: boolean;
  /** Dòng vừa bị bỏ và chỗ cũ của nó, còn hoàn tác được. */
  removed: { name: string; at: number } | null;
  onUndo: () => void;
  onForget: () => void;
  ref?: RefObject<OrderLinesHandle | null>;
}

/** Các dòng của đơn. Dòng vừa thêm hay vừa tăng được cuộn vào chỗ nhìn thấy; dòng vừa bỏ để lại chỗ có nút hoàn tác. */
export function OrderLines(props: OrderLinesProps) {
  const { rows, locked, removed, onUndo, onForget, ref, ...actions } = props;
  const elements = useRef(new Map<string, HTMLLIElement>());
  const place = useRef<HTMLLIElement>(null);
  const before = useRef(rows);
  const guard = useRepeatGuard(true);
  useImperativeHandle(ref, () => ({
    show(id) {
      const element = elements.current.get(id);
      element?.scrollIntoView({ block: "nearest" });
      element?.querySelector<HTMLElement>("button:enabled")?.focus({ preventScroll: true });
    },
  }));
  useEffect(() => {
    const old = before.current;
    before.current = rows;
    const quantities = new Map(old.map(({ line }) => [line.id, line.quantity]));
    const grown = rows.find(({ line }) => line.quantity > (quantities.get(line.id) ?? 0));
    const element = grown && elements.current.get(grown.line.id);
    element?.scrollIntoView({ block: "nearest" });
    // Nút đang giữ bàn phím vừa biến mất: bỏ món thì sang nút hoàn tác, hoàn tác thì về dòng vừa có lại.
    if (rows.length === old.length || document.activeElement !== document.body) return;
    const next = rows.length < old.length ? place.current : element;
    (next?.querySelector<HTMLElement>("button:enabled") ?? document.querySelector("main"))?.focus();
  }, [rows]);
  if (rows.length === 0 && !removed) return <Empty text="Bấm món để thêm vào đơn" />;
  const look = "flex items-start gap-8 border-b border-line py-8 last:border-b-0";
  const items = rows.map((row) => (
    <li
      key={row.line.id}
      ref={(element) => {
        if (element) elements.current.set(row.line.id, element);
        else elements.current.delete(row.line.id);
      }}
      className={look}
    >
      <OrderLineRow row={row} locked={locked} guard={guard} {...actions} />
    </li>
  ));
  if (removed) {
    const gap = (
      <li key="removed" ref={place} className={look}>
        <RemovedRow
          key={`${removed.name} ${removed.at}`}
          name={removed.name}
          onUndo={() => !guard.repeated() && onUndo()}
          onExpire={() => {
            // Các dòng dưới sắp dồn lên.
            guard.mark();
            onForget();
          }}
        />
      </li>
    );
    items.splice(removed.at, 0, gap);
  }
  return (
    <ul aria-label="Món trong đơn" className="min-h-0 grow overflow-y-auto px-12 @max-split:overflow-visible">
      {items}
    </ul>
  );
}
