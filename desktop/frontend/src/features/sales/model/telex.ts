const tones: Record<string, string> = { "\u0301": "S", "\u0300": "F", "\u0309": "R", "\u0303": "X", "\u0323": "J" };

/** Chữ dài hơn thì là tên món, không phải mã tắt. */
const longest = 8;
/** Mã tắt ít khi tình cờ có nhiều dấu hơn, và mỗi dấu làm số cách gõ tăng gấp nhiều lần. */
const mostMarks = 3;

/** Các cách gõ một chữ: chữ gốc, rồi những phím dấu có thể đến sau nó. */
function waysOf(letter: string): string[][] {
  const [base = "", ...marks] = letter.normalize("NFD").toUpperCase();
  if (base === "Đ") return [["D", "D"]];
  const tone = marks.flatMap((mark) => tones[mark] ?? []);
  if (marks.includes("\u0302")) return [[base, base, ...tone]];
  if (marks.includes("\u0306")) return [[base, "W", ...tone]];
  if (marks.includes("\u031B")) return [[base, "W", ...tone], ...(base === "U" ? [["W", ...tone]] : [])];
  return [[base, ...tone]];
}

/** Chèn từng phím của `keys` vào mọi chỗ trong `typed`: bộ gõ nhận phím dấu cả khi nó đến sau vài chữ khác. */
const insert = (typed: string, keys: string[]): string[] =>
  keys.reduce(
    (all, key) =>
      all.flatMap((text) => Array.from({ length: text.length + 1 }, (_, i) => text.slice(0, i) + key + text.slice(i))),
    [typed],
  );

/**
 * Những phím có thể đã được gõ khi bộ gõ Telex đổi mã tắt thành chữ có dấu, viết hoa: gõ `cpdd` thì ô tìm nhận `cpđ`.
 * Rỗng khi chữ không có dấu hoặc không thể là một mã.
 */
export function telexKeys(text: string): string[] {
  const letters = [...text.trim().normalize("NFC")];
  if (letters.length > longest || letters.some((letter) => /\s/.test(letter))) return [];
  const marks = letters.reduce((sum, letter) => sum + (waysOf(letter)[0]?.length ?? 1) - 1, 0);
  if (marks === 0 || marks > mostMarks) return [];
  // Đi từ chữ cuối, nên phím dấu của một chữ chỉ được chèn vào sau chữ đó.
  const typed = letters.reduceRight<string[]>(
    (rests, letter) =>
      waysOf(letter).flatMap(([base = "", ...after]) =>
        rests.flatMap((rest) => insert(rest, after).map((tail) => base + tail)),
      ),
    [""],
  );
  return [...new Set(typed)];
}
