import { type KeyboardEvent, useState } from "react";
import type { Item } from "../model/catalog";
import { ProductTile } from "./ProductTile";

interface ProductGridProps {
  items: Item[];
  counts: ReadonlyMap<string, number>;
  onPick: (item: Item) => void;
}

/** Lưới món. Cả lưới là một điểm dừng của Tab, và mũi tên đi giữa các món còn bán. */
export function ProductGrid({ items, counts, onPick }: ProductGridProps) {
  /** Món mà focus đứng gần nhất. */
  const [visited, setVisited] = useState<string | null>(null);
  const open = items.filter((i) => !i.product.sold_out);
  const stop = (open.find((i) => i.product.id === visited) ?? open[0])?.product.id;

  const press = (event: KeyboardEvent<HTMLElement>) => {
    const tiles = [...event.currentTarget.querySelectorAll<HTMLButtonElement>("button")];
    const at = tiles.findIndex((tile) => tile === event.target);
    const top = tiles[0]?.getBoundingClientRect().top;
    const columns = tiles.filter((tile) => tile.getBoundingClientRect().top === top).length;
    const end = tiles.length;
    const move = {
      ArrowRight: [at + 1, 1],
      ArrowLeft: [at - 1, -1],
      ArrowDown: [at + columns, columns],
      ArrowUp: [at - columns, -columns],
      Home: [0, 1],
      End: [end - 1, -1],
    }[event.key];
    if (at < 0 || !move || event.ctrlKey || event.metaKey || event.altKey) return;
    event.preventDefault();
    const [from = 0, step = 1] = move;
    for (let i = from; i >= 0 && i < end; i += step) {
      const tile = tiles[i];
      if (!tile || tile.disabled) continue;
      tile.focus();
      return;
    }
  };

  return (
    // oxlint-disable-next-line jsx-a11y/no-noninteractive-element-interactions -- Phím nổi lên từ các ô món bên trong.
    <div role="group" aria-label="Món" onKeyDown={press} className="tiles gap-12 p-8">
      {items.map((item) => {
        const { id } = item.product;
        return (
          // WebKit không tính lại chiều cao của nút nằm thẳng trong lưới khi cột đổi bề rộng, nên chữ bị cắt.
          <div key={id} className="flex min-w-0">
            <ProductTile
              item={item}
              count={counts.get(id) ?? 0}
              tabIndex={id === stop ? 0 : -1}
              onPick={onPick}
              onVisit={setVisited}
            />
          </div>
        );
      })}
    </div>
  );
}
