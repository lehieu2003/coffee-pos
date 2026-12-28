import type { Check } from "@/shared/hooks/useForm";
import { parseMoney } from "@/shared/format/money";
import { checkName, checkPrice, priceText } from "./checks";

/** Một size của món hoặc một tùy chọn của nhóm, trong lúc sửa. */
export interface Row {
  /** Tên của dòng trong form, không đổi khi chuyển chỗ. */
  key: string;
  /** null là dòng mới. */
  id: string | null;
  name: string;
  price: string;
  soldOut: boolean;
}

/** Cách gọi và giới hạn của một loại dòng. */
export interface RowKind {
  noun: "size" | "tùy chọn";
  /** Tên danh sách trong hợp đồng API, cũng là tên ô của lỗi cả danh sách. */
  path: "variants" | "modifiers";
  /** Cách gọi dòng đã bỏ. */
  retired: "ngừng bán" | "ngừng dùng";
  priceLabel: "Giá" | "Giá thêm";
  /** Giá điền sẵn của dòng mới. */
  price: string;
  limit: number;
}

export const sizes: RowKind = {
  noun: "size",
  path: "variants",
  retired: "ngừng bán",
  priceLabel: "Giá",
  price: "",
  limit: 20,
};

export const options: RowKind = {
  noun: "tùy chọn",
  path: "modifiers",
  retired: "ngừng dùng",
  priceLabel: "Giá thêm",
  // Phần lớn tùy chọn không cộng tiền.
  price: "0",
  limit: 50,
};

let made = 0;

export const newRow = (kind: RowKind): Row => ({
  key: `new-${++made}`,
  id: null,
  name: "",
  price: kind.price,
  soldOut: false,
});

interface Saved {
  id: string;
  name: string;
  price: number;
  active: boolean;
}

/** Các dòng còn dùng của một mục, để sửa. Dòng đã bỏ thì không hiện. */
export const editRows = <T extends Saved>(saved: T[], soldOut: (row: T) => boolean = () => false): Row[] =>
  saved
    .filter((row) => row.active)
    .map((row) => ({
      key: row.id,
      id: row.id,
      name: row.name,
      price: priceText(row.price),
      soldOut: soldOut(row),
    }));

/** Nội dung để so có gì chưa lưu: 35.000 và 35000 là một giá. */
export const rowsContent = (rows: Row[]) =>
  rows.map(({ key, name, price }) => {
    const parsed = parseMoney(price);
    return [key, name.trim(), parsed.ok ? parsed.value : price.trim()];
  });

/** Nội dung gửi đi, theo thứ tự đang hiện. Dòng không được gửi thì server cho ngừng dùng. */
export const rowsBody = (rows: Row[]) =>
  rows.map(({ id, name, price }, position) => {
    const parsed = parseMoney(price);
    const body = { name: name.trim(), price: parsed.ok ? parsed.value : 0, position, active: true };
    return id === null ? body : { id, ...body };
  });

export const checkRows = (rows: Row[], { noun }: RowKind): Check[] =>
  rows.flatMap(({ key, name, price }): Check[] => [
    [`${key}.name`, checkName(name, `Nhập tên ${noun}`)],
    [`${key}.price`, checkPrice(price)],
  ]);

/** Đổi `variants[0].price` thành tên ô. Dòng không còn trên server thì báo ở tên của dòng đó. */
export function rowField(path: string, rows: Row[]): string {
  const [, index, part] = /\[(\d+)\]\.(\w+)$/.exec(path) ?? [];
  const row = rows[Number(index)];
  return row ? `${row.key}.${part === "id" ? "name" : part}` : path;
}

/**
 * Giải thích lỗi trùng tên ở một ô. Không dòng nào đang hiện có tên đó thì tên thuộc về một dòng đã bỏ, mà form không
 * hiện; server chỉ cho dùng lại nó bằng một dòng mới.
 */
export function explainDuplicate(field: string, rows: Row[], { noun, retired }: RowKind): string {
  const row = rows.find(({ key }) => field === `${key}.name`);
  if (!row || row.id === null) return "";
  const same = (name: string) => name.normalize("NFC").trim().split(/\s+/).join(" ").toLowerCase();
  if (rows.some((other) => other !== row && same(other.name) === same(row.name))) return "";
  const name = row.name.trim();
  const title = noun === "size" ? "Size" : "Tùy chọn";
  return `${title} "${name}" đã ${retired}. Hãy bỏ dòng này rồi thêm ${noun} mới tên "${name}"`;
}
