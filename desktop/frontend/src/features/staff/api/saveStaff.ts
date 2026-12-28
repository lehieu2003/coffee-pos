import { api, ok, type Schemas } from "@/platform/api";
import type { Staff } from "../model/staff";

export const createStaff = (body: Schemas["StaffCreate"]): Promise<Staff> => ok(api.POST("/v1/staff", { body }));

/** Đặt mật khẩu mới cho người khác. */
export const resetPassword = (id: string, password: string) =>
  ok(api.POST("/v1/staff/{id}/password", { params: { path: { id } }, body: { password } }));

/** Đổi mật khẩu của chính mình. */
export const changePassword = (current: string, password: string) =>
  ok(api.POST("/v1/me/password", { body: { current_password: current, new_password: password } }));
