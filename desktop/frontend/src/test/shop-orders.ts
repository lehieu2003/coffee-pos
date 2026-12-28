import type { Schemas } from "@/platform/api";
import type { MenuStore } from "./shop-menu";
import { type Answer, refuse } from "./shop-rules";

const gone = (field: string, message: string) => refuse(409, "item_unavailable", message, field);

/** Ca đang mở của server giả. */
export const openShift = (status: Schemas["ShiftStatus"] = "OPEN"): Schemas["Shift"] => ({
  id: "ca-1",
  status,
  opened_by: { id: "id-lan", display_name: "Lan" },
  opened_at: "2026-12-28T00:00:00Z",
  opening_cash: 500_000,
  movements: [],
  counts: [],
});

/** Báo giá như server tính, từ menu đang có; món không bán được thì trả lỗi của dòng đầu tiên. */
export function quoteOf(menu: MenuStore, lines: Schemas["OrderLineInput"][]): Schemas["Quote"] | Answer {
  const quoted: Schemas["QuoteLine"][] = [];
  const { products, modifier_groups } = menu.shown(false);
  for (const [i, line] of lines.entries()) {
    const product = products.find((p) => p.variants.some((v) => v.id === line.variant_id));
    const variant = product?.variants.find((v) => v.id === line.variant_id);
    if (!product || !variant) return gone(`lines[${i}]`, "Món này đã ngừng bán");
    if (product.sold_out) return gone(`lines[${i}]`, `${product.name} đã hết hàng`);
    const modifiers = modifier_groups.flatMap((g) =>
      g.modifiers
        .filter((m) => line.modifier_ids.includes(m.id))
        .map((m) => ({ group_name: g.name, name: m.name, price: m.price, sold_out: m.sold_out })),
    );
    const out = modifiers.find((m) => m.sold_out);
    if (out) return gone(`lines[${i}]`, `${out.name} của món ${product.name} đã hết hàng`);
    const unit_price = variant.price + modifiers.reduce((sum, m) => sum + m.price, 0);
    quoted.push({
      product_name: product.name,
      variant_name: variant.name,
      unit_price,
      quantity: line.quantity,
      modifiers: modifiers.map(({ group_name, name, price }) => ({ group_name, name, price })),
      note: line.note,
      discount: 0,
      total: unit_price * line.quantity,
    });
  }
  const total = quoted.reduce((sum, line) => sum + line.total, 0);
  return { lines: quoted, subtotal: total, discount: 0, total };
}
