import type { Category, Group, Menu, Product } from "./menu";

/** Mục mà khung chi tiết mở; `item` null là thêm mới. */
export type Subject =
  | { kind: "product"; item: Product | null }
  | { kind: "group"; item: Group | null }
  | { kind: "category"; item: Category | null };

/** Mục có mã `id` trong menu, hoặc null khi không còn. */
export function subjectOf(menu: Menu, kind: Subject["kind"], id: string): Subject | null {
  const find = <T extends { id: string }>(list: T[]) => list.find((item) => item.id === id);
  const product = kind === "product" && find(menu.products);
  if (product) return { kind: "product", item: product };
  const group = kind === "group" && find(menu.modifier_groups);
  if (group) return { kind: "group", item: group };
  const category = kind === "category" && find(menu.categories);
  return category ? { kind: "category", item: category } : null;
}
