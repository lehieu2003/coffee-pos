import type { Shift } from "./model/shift";

const hour = (h: number, minute = 0) =>
  `2026-12-28T${String(h).padStart(2, "0")}:${String(minute).padStart(2, "0")}:00Z`;

export const lan = { id: "id-lan", display_name: "Lan" };
export const hoa = { id: "id-hoa", display_name: "Hoa" };

interface Parts extends Partial<Omit<Shift, "counts">> {
  /** Các lần đếm, cũ nhất trước. */
  counted?: number[];
}

/** Ca mở lúc 07:00 giờ Việt Nam với 500.000đ. */
export function makeShift({ counted = [], ...parts }: Parts = {}): Shift {
  return {
    id: "ca-1",
    status: "OPEN",
    opened_by: lan,
    opened_at: hour(0),
    opening_cash: 500_000,
    movements: [],
    counts: counted.map((counted_cash, i) => ({
      id: `dem-${i + 1}`,
      counted_cash,
      counted_by: lan,
      counted_at: hour(15, i),
    })),
    ...parts,
  };
}
