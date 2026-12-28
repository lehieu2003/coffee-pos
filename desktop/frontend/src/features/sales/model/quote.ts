import type { Schemas } from "@/platform/api";

export type Quote = Schemas["Quote"];
type LineInput = Schemas["OrderLineInput"];

/** Tiền của một dòng, kèm nội dung đã được báo giá. */
export interface PricedLine {
  input: LineInput;
  unit_price: number;
  total: number;
  /** Đơn giá thu ngân đã thấy lúc đầu, khi nó khác đơn giá bây giờ. */
  before?: number;
}

const same = (a: LineInput, b: LineInput) => JSON.stringify(a) === JSON.stringify(b);

/** Tiền của dòng `line`. Dòng chưa đổi thì tiền của báo giá trước vẫn đúng, dù tổng thì không. */
export const priceOf = (lines: readonly PricedLine[], line: LineInput): PricedLine | undefined =>
  lines.find((priced) => same(priced.input, line));

/**
 * Ghi vào `seen` đơn giá đầu tiên của từng món, và thêm `before` cho dòng có giá đã đổi từ đó, để thu ngân nói lại với
 * khách. Số lượng và ghi chú không tính vào đơn giá.
 */
export function remember(seen: Map<string, number>, lines: PricedLine[]): PricedLine[] {
  return lines.map((line) => {
    const key = JSON.stringify([line.input.variant_id, line.input.modifier_ids]);
    const before = seen.get(key) ?? line.unit_price;
    seen.set(key, before);
    return before === line.unit_price ? line : { ...line, before };
  });
}

/** Số thứ tự của dòng mà lỗi nói đến, từ `field` như `lines[1].modifier_ids`; null khi lỗi không về dòng nào. */
export function failedLine(field: string | undefined): number | null {
  const found = /^lines\[(\d+)\]/.exec(field ?? "");
  return found ? Number(found[1]) : null;
}
