import { CoffeeIcon } from "@phosphor-icons/react/dist/csr/Coffee";
import { useRef, useState } from "react";
import { Header } from "@/shared/ui/Header";
import { Page } from "@/shared/ui/Page";
import { Loading } from "@/shared/ui/Loading";
import { LoadError } from "@/shared/ui/LoadError";
import type { TableHandle } from "@/shared/ui/Table";
import { TabPanel } from "@/shared/ui/TabPanel";
import { Tabs } from "@/shared/ui/Tabs";
import { usePanel } from "@/platform/usePanel";
import { useReturnFocus } from "@/shared/hooks/useReturnFocus";
import { useRescueFocus } from "@/shared/hooks/useRescueFocus";
import type { Screen } from "@/platform/screen";
import { matches } from "@/shared/format/search";
import { useSession } from "@/platform/session";
import { AddButton, type AddKind } from "./components/AddButton";
import { FormPanel } from "./components/FormPanel";
import { type Product, visibleItems } from "./model/menu";
import { ListFooter } from "./components/ListFooter";
import { MenuContent } from "./components/MenuContent";
import type { ProductFilter } from "./components/ProductList";
import { useMenu } from "./api/useMenu";
import { type Subject, subjectOf } from "./model/subject";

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
  useRescueFocus(!manage);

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
  const adding = manage
    ? { main: !form, onAdd: (kind: AddKind) => guard(() => open({ kind, item: null })), ref: add }
    : undefined;
  /** Mở form sửa theo danh sách mới nhất: danh sách có thể đã mới hơn trong lúc hỏi. */
  const edit = (kind: Subject["kind"], id: string) =>
    guard(() => {
      const latest = data.peek();
      const subject = latest && subjectOf(latest, kind, id);
      if (subject) open(subject);
    });

  /** Bỏ bộ lọc đang che món vừa lưu. */
  const reveal = ({ category_id, name }: Product) =>
    setFilter(({ category, query }) => ({
      category: category === null ? null : category_id,
      query: matches(name, query) ? query : "",
    }));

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
            onProductSaved={reveal}
          />
        )
      }
    >
      <Header
        title="Menu"
        action={some && adding ? <AddButton kind={tab === "groups" ? "group" : "product"} {...adding} /> : undefined}
      />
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
            <MenuContent
              tab={tab}
              adding={adding}
              menu={menu}
              items={items}
              stock={stock}
              filter={filter}
              onFilter={setFilter}
              editing={form !== null}
              selected={form?.item?.id ?? null}
              onSelect={manage ? ({ id }) => edit("product", id) : undefined}
              onAddCategory={adding && (() => adding.onAdd("category"))}
              onEditCategory={manage ? ({ id }) => edit("category", id) : undefined}
              table={table}
              onEditGroup={manage ? ({ id }) => edit("group", id) : undefined}
              groupControl={(id) => (element) => {
                if (element) pencils.current.set(id, element);
                else pencils.current.delete(id);
              }}
            />
            <ListFooter
              count={tab === "products" ? items.length : 0}
              stale={data.stale}
              retrying={data.retrying}
              onRetry={data.retry}
            />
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
