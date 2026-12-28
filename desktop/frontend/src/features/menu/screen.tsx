import { CoffeeIcon } from "@phosphor-icons/react/dist/csr/Coffee";
import { PlusIcon } from "@phosphor-icons/react/dist/csr/Plus";
import { useRef, useState } from "react";
import { Primary, Secondary } from "@/shared/ui/Button";
import { Header, Page } from "@/shared/ui/Detail";
import { Empty, Loading, LoadError, Stale } from "@/shared/ui/Feedback";
import type { TableHandle } from "@/shared/ui/Table";
import { TabPanel, Tabs } from "@/shared/ui/Tabs";
import { usePanel } from "@/platform/usePanel";
import { useReturnFocus } from "@/shared/hooks/useReturnFocus";
import type { Screen } from "@/platform/screen";
import { matches } from "@/shared/format/search";
import { useSession } from "@/platform/session";
import { FormPanel, type Subject } from "./components/FormPanel";
import { GroupList } from "./components/GroupList";
import { visibleItems } from "./model/menu";
import { type ProductFilter, ProductList } from "./components/ProductList";
import { useMenu } from "./api/useMenu";

const tabs = [
  { id: "products", label: "Món" },
  { id: "groups", label: "Nhóm tùy chọn" },
];

/** Màn menu. Người có menu.manage sửa được mọi thứ; người có menu.availability chỉ đổi được hết hàng. */
export function MenuScreen() {
  const { can } = useSession();
  const manage = can("menu.manage");
  const data = useMenu();
  const { data: menu, stock } = data;
  const [tab, setTab] = useState("products");
  const [filter, setFilter] = useState<ProductFilter>({ category: null, query: "" });
  const { panel: form, saving, isSaving, open, guard, close } = usePanel<Subject>();
  // Vừa mất quyền sửa. Có lại quyền thì form cũ cũng không mở lại.
  if (form && !manage) close();

  const table = useRef<TableHandle>(null);
  const add = useRef<HTMLButtonElement>(null);
  const pencils = useRef(new Map<string, HTMLButtonElement>());
  const returnFocus = useReturnFocus<string | null>(
    () => data.peek() === menu,
    (id) => {
      const pencil = id !== null && pencils.current.get(id);
      if (pencil) pencil.focus();
      else if (!(id !== null && table.current?.focus(id)) && !table.current?.focus()) add.current?.focus();
    },
  );
  const done = (id: string | null) => {
    close();
    returnFocus(id);
  };

  const items = menu ? visibleItems(menu, { ...filter, all: manage }) : [];
  // Khung chi tiết đang mở thì "Lưu" là nút chính, nên nút thêm thành nút phụ.
  const Add = form ? Secondary : Primary;
  const adding = {
    product: { label: "Thêm món", onClick: () => guard(() => open({ kind: "product", item: null })) },
    group: { label: "Thêm nhóm", onClick: () => guard(() => open({ kind: "group", item: null })) },
    category: { label: "Thêm danh mục", onClick: () => guard(() => open({ kind: "category", item: null })) },
  };
  const button = (kind: keyof typeof adding) => manage && <Add {...adding[kind]} icon={PlusIcon} ref={add} />;

  /** Danh sách của tab đang mở, hoặc lời mời thêm mục đầu tiên. */
  const content = () => {
    if (!menu) return null;
    if (tab === "groups") {
      if (menu.modifier_groups.length === 0) {
        return <Empty text="Chưa có nhóm tùy chọn" example="Ví dụ: Đường, đá, topping" action={button("group")} />;
      }
      return (
        <GroupList
          groups={menu.modifier_groups}
          stock={stock}
          onEdit={manage ? (item) => guard(() => open({ kind: "group", item })) : undefined}
          control={(id) => (element) => {
            if (element) pencils.current.set(id, element);
            else pencils.current.delete(id);
          }}
        />
      );
    }
    if (menu.categories.length === 0) return <Empty text="Chưa có danh mục" action={button("category")} />;
    return (
      <ProductList
        menu={menu}
        items={items}
        stock={stock}
        filter={filter}
        onFilter={setFilter}
        editing={form !== null}
        selected={form?.item?.id ?? null}
        onSelect={
          manage
            ? ({ id }) =>
                guard(() => {
                  // Danh sách có thể đã mới hơn trong lúc hỏi.
                  const item = data.peek()?.products.find((p) => p.id === id);
                  if (item) open({ kind: "product", item });
                })
            : undefined
        }
        onEditCategory={manage ? (item) => guard(() => open({ kind: "category", item })) : undefined}
        empty={menu.products.length === 0 && <Empty text="Chưa có món" action={button("product")} />}
        table={table}
      />
    );
  };

  const some = tab === "groups" ? menu?.modifier_groups.length : menu?.categories.length && menu.products.length;
  return (
    <Page
      detail={
        form &&
        menu && (
          <FormPanel
            form={form}
            open={open}
            menu={menu}
            data={data}
            savingKey={saving}
            isSaving={isSaving}
            category={menu.categories.some((c) => c.id === filter.category) ? filter.category : null}
            onLeave={() => guard(() => done(form.item?.id ?? null))}
            onDone={done}
            // Bỏ bộ lọc đang che món vừa lưu.
            onProductSaved={({ category_id, name }) =>
              setFilter(({ category, query }) => ({
                category: category === null ? null : category_id,
                query: matches(name, query) ? query : "",
              }))
            }
          />
        )
      }
    >
      <Header title="Menu" action={some ? button(tab === "groups" ? "group" : "product") : undefined} />
      <Tabs
        label="Phần của menu"
        tabs={tabs}
        value={tab}
        onChange={(next) =>
          guard(() => {
            close();
            setTab(next);
          })
        }
      />
      <TabPanel tab={tab}>
        {data.failure && <LoadError message={data.failure.message} onRetry={data.retry} />}
        {!menu && !data.failure && <Loading />}
        {menu && (
          <>
            {content()}
            {/* Giữ sẵn một dòng, để lời báo dữ liệu cũ không xô nội dung. */}
            <div className="flex min-h-44 w-full shrink-0 items-center">
              {data.stale ? (
                <Stale busy={data.retrying} onRetry={data.retry} />
              ) : (
                tab === "products" &&
                items.length > 0 && (
                  <p role="status" className="text-small text-muted">
                    {items.length} món
                  </p>
                )
              )}
            </div>
          </>
        )}
      </TabPanel>
    </Page>
  );
}

export default {
  id: "menu",
  title: "Menu",
  permission: "menu.read",
  order: 40,
  icon: CoffeeIcon,
  component: MenuScreen,
} satisfies Screen;
