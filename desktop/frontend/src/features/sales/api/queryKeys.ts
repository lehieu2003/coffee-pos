import type { Schemas } from "@/platform/api";

const catalog = ["sales", "catalog"] as const;

/** Khóa truy vấn của màn bán hàng, từ rộng đến hẹp. Báo giá nằm trong `catalog`, vì menu đổi thì giá cũng phải hỏi lại. */
export const salesKeys = {
  catalog,
  menu: (allowed: boolean) => [...catalog, "menu", allowed] as const,
  quote: (lines: Schemas["OrderLineInput"][]) => [...catalog, "quote", lines] as const,
  shift: ["sales", "shift"] as const,
};
