import { MenuStore } from "@/test/shop-menu";

/**
 * Menu mẫu: món một size bấm là xong, món nhiều size, món có nhóm bắt buộc và nhóm không bắt buộc, món hết hàng, và món
 * trùng mã tắt. Mã của món là tên món, mã của size và tùy chọn là "<món hoặc nhóm> <tên>".
 */
export function sampleMenu(): MenuStore {
  const menu = new MenuStore();
  menu.category("Cà phê");
  menu.category("Trà");
  menu.group("Đường", { "50% đường": 0, "100% đường": 0 }, { min_select: 1 });
  menu.group("Topping", { "Trân châu": 5000, Thạch: 7000, "Kem cheese": 9000 }, { max_select: 2 });
  menu.product("Cà phê sữa đá", "Cà phê", { M: 29000 }, { modifier_group_ids: ["Topping"] });
  menu.product("Latte", "Cà phê", { M: 45000, L: 55000 });
  menu.product("Bạc xỉu", "Cà phê", { M: 35000 }, { sold_out: true });
  menu.product("Trà đào", "Trà", { M: 40000 }, { modifier_group_ids: ["Đường", "Topping"] });
  menu.product("Trà đá", "Trà", { M: 5000 });
  return menu;
}
