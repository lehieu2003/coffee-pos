import type { Schemas } from "@/platform/api";

export type Role = Schemas["Role"];

/** Các vai trò theo thứ tự hiện, kèm việc mà vai trò đó làm được. */
export const roles: { id: Role; name: string; does: string }[] = [
  { id: "cashier", name: "Thu ngân", does: "Bán hàng, thu tiền, giao đồ, tra cứu đơn" },
  { id: "barista", name: "Pha chế", does: "Làm món, báo món hết hàng, còn hàng" },
  { id: "server", name: "Giao đồ", does: "Giao đồ, gọi và thu thiết bị báo" },
  { id: "manager", name: "Quản lý", does: "Làm mọi việc, gồm quản lý nhân viên và menu" },
];

/** Tên các vai trò, như "Thu ngân, Pha chế". Vai trò mà bản app này chưa biết thì bỏ qua. */
export const roleNames = (have: readonly string[]): string =>
  roles
    .filter(({ id }) => have.includes(id))
    .map(({ name }) => name)
    .join(", ");
