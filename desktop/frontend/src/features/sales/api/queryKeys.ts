import type { Schemas } from "@/platform/api";

const catalog = ["sales", "catalog"] as const;

/** Khóa truy vấn của màn bán hàng, từ rộng đến hẹp. Báo giá nằm trong `catalog`, vì menu đổi thì giá cũng phải hỏi lại. */
export const salesKeys = {
  catalog,
  menu: (allowed: boolean) => [...catalog, "menu", allowed] as const,
  /** `turn` ở cuối: hai khách mua giống nhau vẫn là hai báo giá, vì giá đã nói với mỗi khách có thể khác nhau. */
  quote: (lines: Schemas["OrderLineInput"][], turn: number) => [...catalog, "quote", lines, turn] as const,
  shift: ["sales", "shift"] as const,
};
