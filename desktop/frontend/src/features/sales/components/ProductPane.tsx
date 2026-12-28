import { memo, type RefObject, useMemo, useState } from "react";
import { Secondary } from "@/shared/ui/Button";
import { Empty } from "@/shared/ui/Empty";
import { Search } from "@/shared/ui/Search";
import { ignoreHeld } from "@/shared/ui/press";
import { type Catalog, type Filter, type Item, only, search } from "../model/catalog";
import { CategoryChips } from "./CategoryChips";
import { ProductTile } from "./ProductTile";

interface ProductPaneProps {
  catalog: Catalog;
  /** Số lượng trong đơn theo mã món. */
  counts: ReadonlyMap<string, number>;
  onPick: (item: Item) => void;
  searchRef: RefObject<HTMLInputElement | null>;
}

/** Ô tìm, danh mục và lưới món. */
export const ProductPane = memo(function ProductPane({ catalog, counts, onPick, searchRef }: ProductPaneProps) {
  const [filter, setFilter] = useState<Filter>({ category: null, query: "" });
  const { query } = filter;
  const items = useMemo(() => search(catalog, filter), [catalog, filter]);
  if (catalog.items.size === 0) return <Empty text="Menu chưa có món nào" />;
  const pickOnly = () => {
    const item = query.trim() === "" ? undefined : only(items, query);
    if (!item || item.product.sold_out) return;
    setFilter({ category: null, query: "" });
    onPick(item);
  };
  return (
    <>
      <div className="shrink-0">
        <Search
          label="Tìm món"
          placeholder="Tên món hoặc mã tắt, phím /"
          value={query}
          onChange={(text) => setFilter({ category: null, query: text })}
          onKeyDown={(event) => {
            ignoreHeld(event);
            if (event.key === "Enter" && !event.repeat && !event.nativeEvent.isComposing) pickOnly();
          }}
          ref={searchRef}
        />
      </div>
      <CategoryChips
        categories={catalog.categories}
        value={query.trim() === "" ? filter.category : null}
        onChange={(category) => setFilter({ category, query: "" })}
      />
      {items.length > 0 ? (
        <div className="-mx-8 min-h-0 grow overflow-y-auto @max-split:overflow-visible">
          <div role="group" aria-label="Món" className="tiles gap-12 p-8">
            {items.map((item) => (
              <ProductTile key={item.product.id} item={item} count={counts.get(item.product.id) ?? 0} onPick={onPick} />
            ))}
          </div>
        </div>
      ) : (
        <Empty
          text="Không tìm thấy món nào"
          action={
            <Secondary
              label="Xem tất cả món"
              onClick={() => {
                setFilter({ category: null, query: "" });
                // Nút này sắp biến mất.
                searchRef.current?.focus();
              }}
            />
          }
        />
      )}
    </>
  );
});
