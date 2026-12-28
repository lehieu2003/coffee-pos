import type { CartItem } from "../cart";
import type { Catalog } from "./catalog";

/** Lý do một dòng không bán được, và cách sửa: bỏ món, hoặc chọn lại size và tùy chọn. */
export interface LineProblem {
  text: string;
  fix: "remove" | "edit";
}

/** So một dòng với menu mới nhất, theo cùng thứ tự mà server kiểm tra. */
export function lineProblem({ items }: Catalog, line: CartItem): LineProblem | null {
  const item = items.get(line.product_id);
  if (!item) return { text: "Đã ngừng bán", fix: "remove" };
  if (item.product.sold_out) return { text: "Hết hàng", fix: "remove" };
  if (!item.product.variants.some((v) => v.id === line.variant_id)) {
    return { text: `Size ${line.variant_name} đã ngừng bán`, fix: "edit" };
  }
  const options = new Map(item.groups.flatMap((g) => g.modifiers).map((m) => [m.id, m]));
  for (const { id, name } of line.modifiers) {
    const option = options.get(id);
    if (!option) return { text: `${name} đã ngừng dùng`, fix: "edit" };
    if (option.sold_out) return { text: `${name} đã hết`, fix: "edit" };
  }
  const chosen = new Set(line.modifiers.map((m) => m.id));
  const wrong = item.groups.find((g) => {
    const n = g.modifiers.filter((m) => chosen.has(m.id)).length;
    return n < g.min_select || n > g.max_select;
  });
  return wrong ? { text: `Cần chọn lại ${wrong.name}`, fix: "edit" } : null;
}
