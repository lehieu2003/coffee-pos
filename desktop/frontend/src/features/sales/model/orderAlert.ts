import type { OrderLine } from "./orderLines";

/** Điều thu ngân phải biết về đơn mà có thể đang nằm ngoài chỗ nhìn thấy. */
export interface OrderAlert {
  /** Dòng cần xem. */
  line: string;
  text: string;
}

/** Đánh dấu một lần đổi giá đã được xem; giá đổi thêm lần nữa thì khác. */
export const priceKey = ({ line, price }: OrderLine): string => `${line.id} ${price?.unit_price}`;

/** Món không bán được đứng trước, vì nó khóa nút thu tiền; rồi đến giá vừa đổi mà chưa xem. */
export function orderAlert(rows: readonly OrderLine[], seenPrices: ReadonlySet<string>): OrderAlert | null {
  const wrong = rows.filter((row) => row.problem);
  const [bad] = wrong;
  if (bad?.problem) {
    const { line, name, problem } = bad;
    // Lời của server có khi đã nêu tên món.
    const said = problem.text.includes(line.product_name) ? problem.text : `${name}: ${problem.text}`;
    return { line: line.id, text: wrong.length > 1 ? `${said}, và ${wrong.length - 1} món khác` : said };
  }
  const changed = rows.filter((row) => row.price?.before !== undefined && !seenPrices.has(priceKey(row)));
  const [first] = changed;
  if (!first) return null;
  const others = changed.length > 1 ? ` và ${changed.length - 1} món khác` : "";
  return { line: first.line.id, text: `Giá ${first.name}${others} vừa đổi` };
}
