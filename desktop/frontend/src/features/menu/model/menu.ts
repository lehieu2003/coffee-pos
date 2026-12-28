import type { Schemas } from "@/platform/api";
import { formatMoney } from "@/shared/format/money";
import { matches } from "@/shared/format/search";

export type Menu = Schemas["Menu"];
export type Category = Schemas["Category"];
export type Product = Schemas["Product"];
export type Group = Schemas["ModifierGroup"];

/** Tên kèm trạng thái khi mục không còn dùng; `retired` là "ngừng bán" hoặc "ngừng dùng". */
export const marked = ({ name, active }: { name: string; active: boolean }, retired: string): string =>
  active ? name : `${name} (${retired})`;

/** Món mà một hàng của bảng hiện. */
export interface Item {
  product: Product;
  /** Món đang bán nhưng không ai thấy, vì danh mục ngừng bán. */
  hidden: boolean;
}

interface Filter {
  /** Danh mục đang chọn, null là tất cả. */
  category: string | null;
  query: string;
  /** Hiện cả món và danh mục ngừng bán. */
  all: boolean;
}

/** Các món cần hiện, theo thứ tự danh mục. */
export function visibleItems(menu: Menu, { category, query, all }: Filter): Item[] {
  const place = new Map(menu.categories.map((c, i) => [c.id, i]));
  const selling = new Set(menu.categories.filter((c) => c.active).map((c) => c.id));
  const only = category !== null && place.has(category) ? category : null;
  return menu.products
    .filter(
      (p) =>
        (only === null || p.category_id === only) &&
        (all || (p.active && selling.has(p.category_id))) &&
        matches(p.name, query),
    )
    .toSorted((a, b) => (place.get(a.category_id) ?? 0) - (place.get(b.category_id) ?? 0))
    .map((product) => ({ product, hidden: product.active && !selling.has(product.category_id) }));
}

/** Giá thấp nhất của các size đang bán, thêm "Từ" khi có nhiều giá. */
export function priceRange({ variants }: Product): string {
  const prices = variants.filter((v) => v.active).map((v) => v.price);
  if (prices.length === 0) return "";
  const low = Math.min(...prices);
  return low === Math.max(...prices) ? formatMoney(low) : `Từ ${formatMoney(low)}`;
}

/** Khách được chọn bao nhiêu tùy chọn trong nhóm. */
export function selectRule({ min_select, max_select }: Group): string {
  if (min_select === max_select) return `Chọn ${min_select}`;
  if (min_select === 0) return `Chọn tối đa ${max_select}`;
  return `Chọn ${min_select} đến ${max_select}`;
}

const byName = (a: { name: string }, b: { name: string }) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0);
const byPosition = (a: { name: string; position: number }, b: { name: string; position: number }) =>
  a.position - b.position || byName(a, b);

/** Thay phần tử cùng ID hoặc thêm mới, rồi xếp lại như server. */
function put<T extends { id: string }>(list: T[], value: T, order: (a: T, b: T) => number): T[] {
  return [...list.filter((x) => x.id !== value.id), value].toSorted(order);
}

export const putCategory = (menu: Menu, saved: Category): Menu => ({
  ...menu,
  categories: put(menu.categories, saved, byPosition),
});
export const putProduct = (menu: Menu, saved: Product): Menu => ({
  ...menu,
  products: put(menu.products, saved, byPosition),
});
export const putGroup = (menu: Menu, saved: Group): Menu => ({
  ...menu,
  modifier_groups: put(menu.modifier_groups, saved, byName),
});

export const maxPosition = 10_000;

/** Danh mục mới đứng sau danh mục cuối. */
export const nextPosition = ({ categories }: Menu) =>
  Math.min(maxPosition, Math.max(0, ...categories.map((c) => c.position + 1)));
