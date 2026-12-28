import type { Schemas } from "@/platform/api";
import { fold, matches } from "@/shared/format/search";
import { telexKeys } from "./telex";

export type Menu = Schemas["Menu"];
export type Product = Schemas["Product"];
export type Group = Schemas["ModifierGroup"];

/** Một món bán được, kèm những gì cần để bán nó. */
export interface Item {
  product: Product;
  /** Mã tắt, như CPSD. Hai món có thể trùng mã. */
  code: string;
  /** Các nhóm tùy chọn, theo thứ tự hỏi khách. */
  groups: Group[];
}

export interface Catalog {
  categories: Schemas["Category"][];
  /** Theo mã món, xếp theo danh mục. */
  items: ReadonlyMap<string, Item>;
}

export interface Filter {
  /** Danh mục đang chọn, null là tất cả. */
  category: string | null;
  query: string;
}

/** Chữ đầu của từng từ, bỏ dấu, viết hoa. */
export const shortCode = (name: string): string =>
  (fold(name).match(/[\p{L}\p{N}]+/gu) ?? []).map((word) => [...word][0]?.toUpperCase()).join("");

/** `menu` là menu mặc định của server, đã bỏ mọi thứ ngừng dùng. */
export function buildCatalog({ categories, products, modifier_groups }: Menu): Catalog {
  const place = new Map(categories.map((c, i) => [c.id, i]));
  const groups = new Map(modifier_groups.map((g) => [g.id, g]));
  const items = products
    .filter((p) => p.variants.length > 0)
    .toSorted((a, b) => (place.get(a.category_id) ?? 0) - (place.get(b.category_id) ?? 0))
    .map((product): Item => ({
      product,
      code: shortCode(product.name),
      groups: product.modifier_group_ids.flatMap((id) => groups.get(id) ?? []),
    }));
  return { categories, items: new Map(items.map((item) => [item.product.id, item])) };
}

/** Các mã tắt mà `query` có thể muốn nói: đúng chữ đã gõ, đ là chữ đầu của từ, hoặc phím mà bộ gõ Telex đã đổi thành dấu. */
function codesOf(query: string): string[] {
  const typed = query.trim().toUpperCase();
  return [...new Set([typed, typed.replaceAll("Đ", "D"), ...telexKeys(typed)])];
}

/** Các món cần hiện. Đang tìm thì tìm trong cả menu, vì người tìm không nhớ món nằm ở danh mục nào. */
export function search({ categories, items }: Catalog, { category, query }: Filter): Item[] {
  const all = [...items.values()];
  if (query.trim() !== "") {
    const codes = codesOf(query);
    return all.filter((i) => codes.some((code) => i.code.startsWith(code)) || matches(i.product.name, query));
  }
  if (!categories.some((c) => c.id === category)) return all;
  return all.filter((i) => i.product.category_id === category);
}

/** Món mà Enter trong ô tìm chọn: món duy nhất đang hiện, hoặc món duy nhất đúng cả mã tắt. */
export function only(items: Item[], query: string): Item | undefined {
  const codes = codesOf(query);
  const exact = items.filter((i) => codes.includes(i.code));
  return exact.length === 1 ? exact[0] : items.length === 1 ? items[0] : undefined;
}

/** Phải hỏi khách trước khi thêm. Món còn lại thì bấm một lần là vào đơn. */
export const needsChoice = ({ product, groups }: Item): boolean =>
  product.variants.length > 1 || groups.some((g) => g.min_select > 0);
