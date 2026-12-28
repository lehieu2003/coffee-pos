import { act, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, vi } from "vitest";
import type { Schemas } from "@/platform/api";
import { renderScreen } from "@/test/render";
import { failure } from "@/test/server";
import { Shop } from "@/test/shop";
import menuScreen from "./screen";

type Role = Schemas["Role"];

export const staleText = "Chưa tải lại được danh sách. Thông tin có thể đã cũ.";
export const broken = () => failure(500, "internal", "Máy chủ đang gặp sự cố.");
export const conflict = () => failure(409, "version_conflict", "Người khác vừa sửa mục này. Hãy tải lại.");

/** Menu mẫu: hai danh mục đang bán, một ngừng bán, và size, nhóm, tùy chọn đã ngừng dùng. */
export function sample(): Shop {
  const shop = new Shop();
  shop.menu.category("Cà phê", { version: 3 });
  shop.menu.category("Trà");
  shop.menu.category("Theo mùa", { active: false });
  shop.menu.group("Đá", {}, { active: false });
  shop.menu.group("Đường", { "Ít đường": 0 });
  const topping = shop.menu.group(
    "Topping",
    { "Trân châu": 5000, Thạch: 7000, "Kem cheese": 9000 },
    { max_select: 3, version: 2 },
  );
  Object.assign(topping.modifiers[2] ?? {}, { active: false, sold_out: true });
  const first = shop.menu.product(
    "Bạc xỉu",
    "Cà phê",
    { M: 35000, L: 45000, XL: 55000 },
    { description: "Nhiều sữa", position: 3, version: 4, modifier_group_ids: ["Đá", "Đường"] },
  );
  Object.assign(first.variants[2] ?? {}, { active: false });
  shop.menu.product("Đen đá", "Cà phê", { M: 25000 }, { position: 4 });
  shop.menu.product("Trà đào", "Theo mùa", { M: 40000 }, { position: 5 });
  return shop;
}

/** Mở màn Menu và chờ lần tải đầu. */
export async function open(roles: Role[] = ["manager"], shop = sample()) {
  const me = shop.person("lan", "Lan", roles);
  shop.install();
  const view = await renderScreen(menuScreen, me.permissions);
  await screen.findByRole("row", { name: "Bạc xỉu" });
  const { user } = view;

  const click = (name: string, role = "button") => user.click(screen.getByRole(role, { name }));
  const fill = async (name: string, text: string) => {
    await user.clear(field(name));
    if (text) await user.type(field(name), text);
  };
  const choose = async (name: string, option: string) => {
    await click(name, "combobox");
    await click(option, "option");
  };
  const edit = async (name: string) => {
    await click(name, "row");
    await screen.findByRole("heading", { name: "Sửa món" });
  };
  const editGroup = async (name: string) => {
    await click("Nhóm tùy chọn", "tab");
    await click(`Sửa nhóm ${name}`);
    await screen.findByRole("heading", { name: "Sửa nhóm" });
  };
  const save = () => click("Lưu");
  const editCategory = async (name: string) => {
    await click(name);
    await click("Sửa danh mục");
  };
  /** Sửa tên món Bạc xỉu và lưu. */
  const saveOther = async () => {
    await edit("Bạc xỉu");
    await fill("Tên món", "Bạc xỉu đá");
    await save();
    await screen.findByText("Đã lưu Bạc xỉu đá");
  };
  return { ...view, shop, click, fill, choose, edit, editGroup, editCategory, save, saveOther };
}

export const field = (name: string) =>
  screen.getByRole<HTMLInputElement>(name === "Tìm món" ? "searchbox" : "textbox", { name });
export const soldOut = (name: string) => screen.getByRole("switch", { name: `Hết hàng: ${name}` });
export const missing = (...texts: (string | RegExp)[]) => {
  for (const text of texts) expect(screen.queryByText(text)).not.toBeInTheDocument();
};
/** Chờ `op` được gọi đủ `n` lần, và chỉ `n` lần. */
export async function calls<B>(shop: Shop, op: string, n: number): Promise<B[]> {
  await waitFor(() => expect(shop.of(op).length).toBeGreaterThanOrEqual(n));
  expect(shop.of(op)).toHaveLength(n);
  return shop.of(op).map((call) => call.body as B);
}
/** Để các kết quả đang trên đường về kịp hiện ra. */
export const settle = () => act(() => vi.advanceTimersByTimeAsync(50));

/** Đồng hồ giả của một file test: chạy như thật, và tua được để thử việc tự tải lại. */
export function fakeClock(): void {
  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
  });
  afterEach(() => {
    vi.useRealTimers();
  });
}
