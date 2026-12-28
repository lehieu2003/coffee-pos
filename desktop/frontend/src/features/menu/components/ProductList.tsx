import { type ReactNode, type RefObject, useRef } from "react";
import { Secondary } from "@/shared/ui/Button";
import { Empty } from "@/shared/ui/Empty";
import { Search } from "@/shared/ui/Search";
import { Select } from "@/shared/ui/Select";
import type { TableHandle } from "@/shared/ui/Table";
import { CategoryRail } from "./CategoryRail";
import { type Category, type Item, marked, type Menu, type Product } from "../model/menu";
import { ProductTable } from "./ProductTable";
import type { Stock } from "../api/useStock";

export interface ProductFilter {
  category: string | null;
  query: string;
}

interface ProductListProps {
  menu: Menu;
  items: Item[];
  stock: Stock;
  filter: ProductFilter;
  onFilter: (filter: ProductFilter) => void;
  /** Khung chi tiết đang mở cần chỗ, nên danh mục chuyển thành ô chọn. */
  editing: boolean;
  selected: string | null;
  /** Không nêu ba hàm này khi người dùng không được sửa menu. */
  onSelect?: (product: Product) => void;
  onAddCategory?: () => void;
  onEditCategory?: (category: Category) => void;
  /** Hiện thay cho ô tìm và bảng khi menu chưa có món nào. */
  empty: ReactNode;
  table: RefObject<TableHandle | null>;
}

/** Danh mục, ô tìm và bảng món. */
export function ProductList(props: ProductListProps) {
  const { menu, items, stock, filter, onFilter, editing, selected, onSelect, onEditCategory, empty, table } = props;
  const search = useRef<HTMLInputElement>(null);
  const name = (id: string | null) => {
    const category = menu.categories.find((c) => c.id === id);
    return category ? marked(category, "ngừng bán") : "Tất cả";
  };
  return (
    <div className="flex min-h-0 grow gap-24 @max-split:flex-col">
      {!editing && (
        <CategoryRail
          categories={menu.categories}
          value={filter.category}
          onChange={(category) => onFilter({ ...filter, category })}
          onAdd={props.onAddCategory}
          onEdit={onEditCategory}
        />
      )}
      <div className="flex min-h-0 min-w-0 grow basis-0 flex-col gap-16 @max-split:basis-auto">
        {empty || (
          <>
            <div className="flex shrink-0 items-end gap-8">
              <div className="min-w-0 grow basis-0">
                <Search
                  label="Tìm món"
                  placeholder="Tên món"
                  value={filter.query}
                  onChange={(query) => onFilter({ ...filter, query })}
                  ref={search}
                />
              </div>
              {editing && (
                <div className="min-w-0 grow basis-0">
                  <Select
                    label="Lọc danh mục"
                    value={{ id: filter.category }}
                    same={(a, b) => a.id === b.id}
                    onChange={({ id }) => onFilter({ ...filter, category: id })}
                    options={[null, ...menu.categories.map((c) => c.id)].map((id) => ({ id }))}
                    name={({ id }) => name(id)}
                  />
                </div>
              )}
            </div>
            {items.length > 0 ? (
              <ProductTable ref={table} items={items} stock={stock} selected={selected} onSelect={onSelect} />
            ) : (
              <Empty
                text="Không tìm thấy món nào"
                action={
                  <Secondary
                    label="Xem tất cả món"
                    onClick={() => {
                      onFilter({ category: null, query: "" });
                      // Nút này sắp biến mất.
                      search.current?.focus();
                    }}
                  />
                }
              />
            )}
          </>
        )}
      </div>
    </div>
  );
}
