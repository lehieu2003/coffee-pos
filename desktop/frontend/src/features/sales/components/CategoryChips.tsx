import { ignoreHeld, takeFocus } from "@/shared/ui/press";
import type { Catalog } from "../model/catalog";

interface CategoryChipsProps {
  categories: Catalog["categories"];
  /** Danh mục đang chọn, null là tất cả. */
  value: string | null;
  onChange: (id: string | null) => void;
}

/** Hàng danh mục trên lưới món; nhiều danh mục thì xuống dòng, và cuộn dọc khi chiếm quá một phần ba màn. */
export function CategoryChips({ categories, value, onChange }: CategoryChipsProps) {
  const picked = categories.find((c) => c.id === value)?.id ?? null;
  return (
    <div
      role="group"
      aria-label="Danh mục"
      className="-mx-4 flex max-h-1/3 shrink-0 flex-wrap gap-8 overflow-y-auto p-4 @max-split:max-h-none"
    >
      {[{ id: null, name: "Tất cả" }, ...categories].map(({ id, name }) => (
        <button
          key={id ?? ""}
          type="button"
          aria-pressed={id === picked}
          onKeyDown={ignoreHeld}
          onClick={(event) => {
            takeFocus(event);
            onChange(id);
          }}
          className="min-h-44 max-w-full rounded-control border border-line px-16 py-8 font-semibold wrap-anywhere transition-colors hover:bg-surface-hover active:bg-surface-pressed aria-pressed:border-accent aria-pressed:bg-accent-tint aria-pressed:text-accent"
        >
          {name}
        </button>
      ))}
    </div>
  );
}
