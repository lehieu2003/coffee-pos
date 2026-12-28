import type { RefObject } from "react";
import { enterDetail } from "@/shared/ui/enterDetail";
import { Status } from "@/shared/ui/Status";
import { type Column, Table, type TableHandle } from "@/shared/ui/Table";
import { Availability } from "./Availability";
import { type Item, priceRange, type Product } from "../model/menu";
import type { Stock } from "../api/useStock";

interface ProductTableProps {
  items: Item[];
  stock: Stock;
  /** Món đang sửa. */
  selected: string | null;
  /** Không nêu khi người dùng không được sửa món. */
  onSelect?: (product: Product) => void;
  ref: RefObject<TableHandle | null>;
}

const columns = (stock: Stock): Column<Item>[] => [
  {
    title: "Món",
    cell: ({ product, hidden }) => (
      <>
        <span className="max-w-full font-semibold wrap-break-word">{product.name}</span>
        {/* Bảng hẹp thì không có cột giá. */}
        <span className="hidden digits text-small text-muted @max-narrow:block">{priceRange(product)}</span>
        {hidden && <Status tone="warning">Đang ẩn: danh mục ngừng bán</Status>}
        {!product.active && <Status tone="neutral">Ngừng bán</Status>}
      </>
    ),
  },
  { title: "Giá", size: "column", end: true, extra: true, cell: ({ product }) => priceRange(product) },
  {
    title: "Hết hàng",
    size: "column",
    cell: ({ product }, tabIndex) => <Availability kind="products" item={product} stock={stock} tabIndex={tabIndex} />,
  },
];

/** Bảng món. */
export function ProductTable({ items, stock, selected, onSelect, ref }: ProductTableProps) {
  return (
    <Table
      ref={ref}
      label="Danh sách món"
      columns={columns(stock)}
      groups={[{ rows: items }]}
      rowKey={({ product }) => product.id}
      rowLabel={({ product }) => product.name}
      selected={selected}
      onSelect={onSelect && (({ product }) => onSelect(product))}
      onEnter={enterDetail}
    />
  );
}
