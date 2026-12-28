import type { ComponentProps } from "react";
import { Empty } from "@/shared/ui/Empty";
import { AddButton, type Adding } from "./AddButton";
import { GroupList } from "./GroupList";
import { ProductList } from "./ProductList";

interface MenuContentProps extends Omit<ComponentProps<typeof ProductList>, "empty"> {
  tab: string;
  /** Không nêu khi người dùng không được thêm. */
  adding?: Adding;
  onEditGroup: ComponentProps<typeof GroupList>["onEdit"];
  groupControl: ComponentProps<typeof GroupList>["control"];
}

/** Danh sách của tab đang mở, hoặc lời mời thêm mục đầu tiên. */
export function MenuContent({ tab, adding, onEditGroup, groupControl, ...products }: MenuContentProps) {
  const { menu, stock } = products;
  if (tab === "groups") {
    if (menu.modifier_groups.length === 0) {
      return (
        <Empty
          text="Chưa có nhóm tùy chọn"
          example="Ví dụ: Đường, đá, topping"
          action={adding && <AddButton kind="group" {...adding} />}
        />
      );
    }
    return <GroupList groups={menu.modifier_groups} stock={stock} onEdit={onEditGroup} control={groupControl} />;
  }
  if (menu.categories.length === 0) {
    return <Empty text="Chưa có danh mục" action={adding && <AddButton kind="category" {...adding} />} />;
  }
  const none = menu.products.length === 0;
  return (
    <ProductList
      {...products}
      empty={none && <Empty text="Chưa có món" action={adding && <AddButton kind="product" {...adding} />} />}
    />
  );
}
