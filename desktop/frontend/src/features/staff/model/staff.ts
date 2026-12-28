import type { Schemas } from "@/platform/api";
import { type Role, roles } from "./roles";
import { fold, matches } from "@/shared/format/search";

export type Staff = Schemas["Staff"];

/** Cách gọi một người trong câu hỏi: hai người có thể trùng tên hiển thị. */
export const named = ({ display_name, username }: Staff): string => `${display_name} (${username})`;

export const matchesStaff = ({ display_name, username }: Staff, query: string): boolean =>
  matches(`${display_name} ${username}`, query);

/** Thay người cùng ID hoặc thêm mới. Vị trí gần đúng; thứ tự chuẩn đến cùng lần tải lại. */
export function putStaff(list: Staff[], saved: Staff): Staff[] {
  const order = (a: Staff, b: Staff) =>
    fold(a.display_name).localeCompare(fold(b.display_name)) || a.username.localeCompare(b.username);
  return [...list.filter(({ id }) => id !== saved.id), saved].toSorted(order);
}

/** Các vai trò mà người dùng đã thêm và bỏ. */
export interface RoleEdits {
  add: Role[];
  remove: Role[];
}

/** Áp thay đổi lên `have`. Vai trò mà bản app này chưa biết thì giữ nguyên. */
export function applyEdits({ add, remove }: RoleEdits, have: Role[]): Role[] {
  const known = roles.map(({ id }) => id);
  return [
    ...known.filter((role) => add.includes(role) || (have.includes(role) && !remove.includes(role))),
    ...have.filter((role) => !known.includes(role)),
  ];
}

/** So hai danh sách vai trò, không kể thứ tự. */
export const sameRoles = (a: Role[], b: Role[]): boolean => String(a.toSorted()) === String(b.toSorted());
