import type { CartItem } from "../cart";
import type { Group, Item } from "./catalog";

/** Những gì thu ngân đang chọn cho một món. */
export interface Choice {
  variant: string | null;
  modifiers: string[];
  quantity: number;
  note: string;
}

/** Bỏ size và tùy chọn không còn bán, để thu ngân chọn lại. */
export function prune({ product, groups }: Pick<Item, "product" | "groups">, choice: Choice): Choice {
  const usable = new Set(groups.flatMap((g) => g.modifiers.filter((m) => !m.sold_out).map((m) => m.id)));
  return {
    ...choice,
    variant: product.variants.some((v) => v.id === choice.variant) ? choice.variant : null,
    modifiers: choice.modifiers.filter((id) => usable.has(id)),
  };
}

/**
 * Bắt đầu chọn một món, hoặc sửa `line`. Món nhiều size thì không chọn sẵn, vì chọn sẵn làm bán nhầm size mà không ai
 * thấy.
 */
export function startChoice({ product, groups }: Item, line?: CartItem): Choice {
  const { variants } = product;
  if (!line) {
    const single = variants.length === 1 ? variants[0] : undefined;
    return { variant: single?.id ?? null, modifiers: [], quantity: 1, note: "" };
  }
  const { variant_id: variant, quantity, note } = line;
  return prune({ product, groups }, { variant, modifiers: line.modifiers.map((m) => m.id), quantity, note });
}

const chosenIn = (group: Group, chosen: string[]) => chosen.filter((id) => group.modifiers.some((m) => m.id === id));

/** Nhóm chọn nhiều đã đủ, nên phải bỏ bớt mới chọn được cái khác. Nhóm chọn một thì bấm cái khác là đổi. */
export const isFull = (group: Group, chosen: string[]): boolean =>
  group.max_select > 1 && chosenIn(group, chosen).length >= group.max_select;

/** Các tùy chọn đang chọn sau khi bấm `id` trong `group`. */
export function toggle(group: Group, chosen: string[], id: string): string[] {
  if (chosen.includes(id)) return chosen.filter((other) => other !== id);
  if (isFull(group, chosen)) return chosen;
  const inGroup = group.max_select === 1 ? chosenIn(group, chosen) : [];
  return [...chosen.filter((other) => !inGroup.includes(other)), id];
}

/** Phần của khung chọn món: size, hoặc một nhóm tùy chọn. */
export const sizePart = { id: "size", name: "Size" };

/** Một phần chưa bán được: chọn chưa đủ, hoặc quá `max` vì nhóm vừa bị giảm số được chọn. */
export interface Unmet {
  id: string;
  name: string;
  max?: number;
}

/** Những phần chưa đạt, theo thứ tự trên màn. */
export function unmet({ product, groups }: Item, { variant, modifiers }: Choice): Unmet[] {
  const size = product.variants.some((v) => v.id === variant) ? [] : [sizePart];
  const wrong = groups.flatMap((group): Unmet[] => {
    const { id, name, min_select, max_select } = group;
    const count = chosenIn(group, modifiers).length;
    if (count > max_select) return [{ id, name, max: max_select }];
    return count < min_select ? [{ id, name }] : [];
  });
  return [...size, ...wrong];
}

/** Món để đưa vào giỏ, hoặc null khi chưa có size. */
export function toCartItem({ product, groups }: Item, choice: Choice): CartItem | null {
  const variant = product.variants.find((v) => v.id === choice.variant);
  if (!variant) return null;
  return {
    product_id: product.id,
    product_name: product.name,
    variant_id: variant.id,
    variant_name: variant.name,
    modifiers: groups
      .flatMap((g) => g.modifiers)
      .filter((m) => choice.modifiers.includes(m.id))
      .map(({ id, name }) => ({ id, name })),
    quantity: choice.quantity,
    note: choice.note,
  };
}

export const maxQuantity = 99;
export const maxNote = 200;

/** Câu báo lỗi của ô số lượng, rỗng khi đúng. */
export function checkQuantity(text: string): string {
  const n = /^\d+$/.test(text.trim()) ? Number(text) : 0;
  return n >= 1 && n <= maxQuantity ? "" : `Nhập số từ 1 đến ${maxQuantity}`;
}
