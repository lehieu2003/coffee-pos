import { PencilSimpleIcon } from "@phosphor-icons/react/dist/csr/PencilSimple";
import { PlusIcon } from "@phosphor-icons/react/dist/csr/Plus";
import { ignoreHeld, takeFocus } from "@/shared/ui/press";
import { Secondary } from "@/shared/ui/Button";
import { Status } from "@/shared/ui/Status";
import type { Category } from "../model/menu";

interface CategoryRailProps {
  categories: Category[];
  /** Danh mục đang chọn, null là tất cả. */
  value: string | null;
  onChange: (id: string | null) => void;
  /** Mở form thêm (null) hoặc sửa danh mục; không nêu khi người dùng không được sửa. */
  onEdit?: (category: Category | null) => void;
}

/** Các danh mục bên trái bảng món. */
export function CategoryRail({ categories, value, onChange, onEdit }: CategoryRailProps) {
  const picked = categories.find((c) => c.id === value);
  return (
    <div className="flex h-full w-rail shrink-0 flex-col gap-12 @max-split:h-auto @max-split:w-full">
      <div role="group" aria-label="Danh mục" className="flex min-h-0 grow flex-col gap-8 overflow-y-auto p-4">
        {[null, ...categories].map((category) => (
          <button
            key={category?.id ?? ""}
            type="button"
            aria-current={category?.id === picked?.id ? "true" : undefined}
            onKeyDown={ignoreHeld}
            onClick={(event) => {
              takeFocus(event);
              onChange(category?.id ?? null);
            }}
            className="flex min-h-44 w-full shrink-0 flex-col items-start justify-center gap-4 rounded-control px-12 py-8 text-left transition-colors hover:bg-surface-hover active:bg-surface-pressed aria-[current=true]:bg-accent-tint aria-[current=true]:font-semibold aria-[current=true]:text-accent"
          >
            <span className="max-w-full wrap-break-word">{category?.name ?? "Tất cả"}</span>{" "}
            {category && !category.active && <Status tone="neutral">Ngừng bán</Status>}
          </button>
        ))}
      </div>
      {onEdit && (
        <>
          {picked && <Secondary label="Sửa danh mục" icon={PencilSimpleIcon} wide onClick={() => onEdit(picked)} />}
          <Secondary label="Thêm danh mục" icon={PlusIcon} wide onClick={() => onEdit(null)} />
        </>
      )}
    </div>
  );
}
