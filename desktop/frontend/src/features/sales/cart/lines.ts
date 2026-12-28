import type { Schemas } from "@/platform/api";
import type { CartItem, CartLine } from "./data";
import { CartError } from "./errors";

const maxLines = 50;

export function isQuantity(value: unknown): value is number {
  return Number.isInteger(value) && Number(value) >= 1 && Number(value) <= 99;
}

export type Lines = readonly CartLine[];

/** Ghi chú ở dạng server lưu, để cùng một ghi chú gõ bằng hai bộ gõ không thành hai dòng. */
const clean = (item: CartItem): CartItem => ({ ...item, note: item.note.normalize("NFC").trim() });

const contentOf = (item: CartItem) =>
  JSON.stringify([item.variant_id, item.modifiers.map((m) => m.id).toSorted(), item.note]);

export function orderInput(lines: Lines, expected_total: number): Schemas["OrderInput"] {
  return {
    lines: lines.map(({ variant_id, modifiers, quantity, note }) => ({
      variant_id,
      modifier_ids: modifiers.map((m) => m.id),
      quantity,
      note,
    })),
    expected_total,
  };
}

/** Đưa một dòng vừa bỏ về chỗ `at`. Món đó đã được thêm lại thì cộng vào dòng mới, thay vì thành hai dòng giống nhau. */
export function putBack(lines: Lines, line: CartLine, at: number): CartLine[] | CartError {
  if (lines.some((l) => contentOf(l) === contentOf(line))) return place(lines, line);
  return lines.length >= maxLines ? new CartError("too_many_lines") : lines.toSpliced(at, 0, line);
}

/** Đặt `item` vào dòng `id`, hoặc thành dòng mới ở cuối khi không nêu `id`; giống một dòng khác thì gộp vào dòng ấy. */
export function place(lines: Lines, item: CartItem, id?: string): CartLine[] | CartError {
  if (id !== undefined && !lines.some((l) => l.id === id)) return new CartError("line_gone");
  const cleaned = clean(item);
  const same = lines.find((l) => l.id !== id && contentOf(l) === contentOf(cleaned));
  const quantity = cleaned.quantity + (same?.quantity ?? 0);
  if (!isQuantity(cleaned.quantity) || !isQuantity(quantity)) return new CartError("quantity");
  if (same) return lines.filter((l) => l.id !== id).map((l) => (l === same ? { ...l, quantity } : l));
  if (id !== undefined) return lines.map((l) => (l.id === id ? { ...cleaned, id } : l));
  if (lines.length >= maxLines) return new CartError("too_many_lines");
  return [...lines, { ...cleaned, id: crypto.randomUUID() }];
}
