import { useEffect, useRef } from "react";
import { Empty } from "@/shared/ui/Empty";
import type { OrderLine } from "../model/orderLines";
import { type LineActions, OrderLineRow } from "./OrderLineRow";

interface OrderLinesProps extends LineActions {
  rows: OrderLine[];
  locked: boolean;
}

/** Các dòng của đơn. Dòng vừa thêm hay vừa tăng được cuộn vào chỗ nhìn thấy. */
export function OrderLines({ rows, locked, ...actions }: OrderLinesProps) {
  const elements = useRef(new Map<string, HTMLLIElement>());
  const before = useRef(rows);
  useEffect(() => {
    const old = before.current;
    before.current = rows;
    const quantities = new Map(old.map(({ line }) => [line.id, line.quantity]));
    const grown = rows.find(({ line }) => line.quantity > (quantities.get(line.id) ?? 0));
    if (grown) elements.current.get(grown.line.id)?.scrollIntoView({ block: "nearest" });
    // Dòng đang giữ bàn phím vừa bị bỏ thì bàn phím sang dòng kế.
    if (rows.length >= old.length || document.activeElement !== document.body) return;
    const at = old.findIndex(({ line }) => !elements.current.has(line.id));
    const next = rows[Math.min(at, rows.length - 1)];
    const button = next && elements.current.get(next.line.id)?.querySelector<HTMLElement>("button:enabled");
    (button ?? document.querySelector("main"))?.focus();
  }, [rows]);
  if (rows.length === 0) return <Empty text="Bấm món để thêm vào đơn" />;
  return (
    <ul aria-label="Món trong đơn" className="min-h-0 grow overflow-y-auto px-12 @max-split:overflow-visible">
      {rows.map((row) => (
        <li
          key={row.line.id}
          ref={(element) => {
            if (element) elements.current.set(row.line.id, element);
            else elements.current.delete(row.line.id);
          }}
          className="flex items-start gap-8 border-b border-line py-8 last:border-b-0"
        >
          <OrderLineRow row={row} locked={locked} {...actions} />
        </li>
      ))}
    </ul>
  );
}
