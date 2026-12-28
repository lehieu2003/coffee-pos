import type { MutationKey } from "@tanstack/react-query";
import { CategoryForm } from "./category-form";
import { GroupForm } from "./group-form";
import type { Category, Group, Menu, Product } from "./menu";
import { ProductForm } from "./product-form";
import type { MenuData } from "./use-menu";

/** Mục mà khung chi tiết mở; `item` null là thêm mới. */
export type Subject =
  | { kind: "product"; item: Product | null }
  | { kind: "group"; item: Group | null }
  | { kind: "category"; item: Category | null };

interface FormPanelProps {
  form: Subject & { key: number };
  open: (subject: Subject) => void;
  menu: Menu;
  data: MenuData;
  savingKey: MutationKey;
  isSaving: () => boolean;
  /** Danh mục đang lọc, chọn sẵn cho món mới. */
  category: string | null;
  onLeave: () => void;
  onDone: (id: string | null) => void;
  onProductSaved: (product: Product) => void;
}

/** Form của loại mục đang mở. */
export function FormPanel({ form, open, category, onProductSaved, ...common }: FormPanelProps) {
  switch (form.kind) {
    case "product":
      return (
        <ProductForm
          key={form.key}
          {...common}
          item={form.item}
          category={category}
          onReplace={(item) => open({ kind: "product", item })}
          onSaved={onProductSaved}
        />
      );
    case "group":
      return (
        <GroupForm key={form.key} {...common} item={form.item} onReplace={(item) => open({ kind: "group", item })} />
      );
    case "category":
      return (
        <CategoryForm
          key={form.key}
          {...common}
          item={form.item}
          onReplace={(item) => open({ kind: "category", item })}
        />
      );
  }
}
