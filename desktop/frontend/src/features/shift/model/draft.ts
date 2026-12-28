import { cashValue } from "./cash";

/** Mệnh giá đang lưu hành và còn gặp ở quán, lớn trước như khi xếp tiền. Có đồng nhỏ hơn thì nhập tổng. */
export const denominations = [500_000, 200_000, 100_000, 50_000, 20_000, 10_000, 5000, 2000, 1000, 500] as const;

/** Những gì đang nhập để đếm và chốt một ca. Nằm trên đĩa, nên tắt app rồi mở lại vẫn còn. */
export interface Draft {
  shift_id: string;
  /** Đang ở bước đếm. Quay lại thì false, và số đã nhập vẫn còn. */
  counting: boolean;
  /** Cách đếm đang mở. Mỗi cách giữ số của nó. */
  by: "notes" | "total";
  /** Số tờ của từng mệnh giá, đúng như đã gõ. */
  notes: Record<string, string>;
  total: string;
  /** Ghi chú lúc chốt. */
  note: string;
}

export const emptyDraft = (shift_id: string): Draft => ({
  shift_id,
  counting: false,
  by: "notes",
  notes: {},
  total: "",
  note: "",
});

/** Bỏ số đếm và giữ phần còn lại. */
export const withoutCount = (draft: Draft): Draft => ({ ...draft, notes: {}, total: "" });

const maxNotes = 99_999;

/** Số tờ trong ô: ô trống là 0, null khi gõ sai. */
export function noteCount(text: string): number | null {
  const trimmed = text.trim();
  if (trimmed === "") return 0;
  const count = /^\d+$/.test(trimmed) ? Number(trimmed) : Number.NaN;
  return count <= maxNotes ? count : null;
}

export const noteProblem = (text: string): string => (noteCount(text) === null ? "Nhập số tờ, như 12" : "");

const isEmpty = (notes: Draft["notes"]) => Object.values(notes).every((text) => text.trim() === "");

/** Chưa nhập số nào ở cả hai cách. */
export const isBlank = ({ notes, total }: Draft): boolean => isEmpty(notes) && total.trim() === "";

/** Tổng theo cách đếm đang mở, null khi chưa nhập gì hoặc có ô gõ sai. */
export function tally({ by, notes, total }: Draft): number | null {
  if (by === "total") return cashValue(total);
  if (isEmpty(notes)) return null;
  let sum = 0;
  for (const value of denominations) {
    const count = noteCount(notes[value] ?? "");
    if (count === null) return null;
    sum += count * value;
  }
  return sum;
}
