import { useEffect, useRef } from "react";
import { api, ok } from "@/platform/api";
import { useChanges } from "@/platform/changes";
import { useList } from "@/platform/useList";
import { can, useSession } from "@/platform/session";
import type { Menu } from "../model/menu";
import { menuKeys } from "./queryKeys";
import { saveCategory, saveGroup, saveProduct } from "./saveMenu";
import { savePhoto } from "./savePhoto";
import { useStock } from "./useStock";

/**
 * Menu và trạng thái hết hàng. Các việc được đếm theo thứ tự: menu nhớ bước mà nó bắt đầu được đọc, và công tắc được
 * server xác nhận sau bước đó thì thắng menu. Nhờ vậy một lần tải chậm không tự bật tắt công tắc.
 */
export function useMenu() {
  const steps = useRef(0);
  const list = useList(menuKeys.all, async (signal) => {
    const step = ++steps.current;
    const query = { include_inactive: can("menu.manage") };
    const menu: Menu = await ok(api.GET("/v1/menu", { params: { query }, signal }));
    return { menu, step };
  });
  const { change, reload } = list;
  useChanges({ menu: menuKeys.all });

  const { can: allowed } = useSession();
  const manage = allowed("menu.manage");
  // Quyền đổi thì menu cần đọc cũng khác.
  const loadedAs = useRef(manage);
  useEffect(() => {
    if (loadedAs.current === manage) return;
    loadedAs.current = manage;
    reload();
  });

  return {
    ...list,
    data: list.data?.menu,
    fetchLatest: async () => (await list.fetchLatest()).menu,
    peek: () => list.peek()?.menu,
    /** Đưa kết quả vừa lưu vào menu đang hiện, rồi đọc lại từ server. */
    saved: (edit: (menu: Menu) => Menu) => {
      change(({ menu, step }) => ({ menu: edit(menu), step }));
      reload();
    },
    /** Các việc lưu. `item` null là thêm mới. */
    save: { product: saveProduct, group: saveGroup, category: saveCategory, photo: savePhoto },
    stock: useStock(list.data?.step ?? 0, () => ++steps.current, list.recover),
  };
}

export type MenuData = ReturnType<typeof useMenu>;
