import type { Schemas } from "@/platform/api";
import type { CartLine } from "../cart";
import type { Catalog } from "./catalog";
import { type LineProblem, lineProblem } from "./lineProblem";
import { type PricedLine, priceOf } from "./quote";

/** Một dòng của đơn cùng mọi điều cần hiện về nó. */
export interface OrderLine {
  line: CartLine;
  /** Tên món; món có nhiều size thì kèm size. */
  name: string;
  problem: LineProblem | null;
  /** Không có khi dòng vừa đổi và chưa được báo giá. */
  price?: PricedLine;
}

interface Known {
  /** null khi chưa có menu. */
  catalog: Catalog | null;
  /** Các dòng như được gửi đi, cùng thứ tự với giỏ. */
  inputs: Schemas["OrderLineInput"][];
  priced: PricedLine[];
  /** Dòng bị server từ chối ở lần báo giá gần nhất. */
  refused: { line: number | null; message: string } | null;
}

/** Ghép giỏ với menu và báo giá. Server có thể biết một món vừa hết trước khi menu ở đây được tải lại. */
export function orderLines(lines: readonly CartLine[], { catalog, inputs, priced, refused }: Known): OrderLine[] {
  return lines.map((line, i) => {
    const input = inputs[i];
    const fromMenu = catalog && lineProblem(catalog, line);
    const fromServer: LineProblem | null = refused?.line === i ? { text: refused.message, fix: "edit" } : null;
    const single = catalog?.items.get(line.product_id)?.product.variants.length === 1;
    const name = single ? line.product_name : `${line.product_name} ${line.variant_name}`;
    return { line, name, problem: fromMenu ?? fromServer, price: input && priceOf(priced, input) };
  });
}

/** Số lượng của mọi dòng cộng lại. */
export const countItems = (lines: readonly CartLine[]): number => lines.reduce((sum, l) => sum + l.quantity, 0);

/** Số lượng theo mã món, để hiện trên ô món. */
export function countByProduct(lines: readonly CartLine[]): Map<string, number> {
  const counts = new Map<string, number>();
  for (const { product_id, quantity } of lines) counts.set(product_id, (counts.get(product_id) ?? 0) + quantity);
  return counts;
}
