import { api, ok, type Schemas } from "@/platform/api";
import { ApiError } from "@/platform/errors";
import { applyEdits, type RoleEdits, sameRoles, type Staff } from "../model/staff";

/** Lỗi của lần đọc trước khi ghi: chắc chắn chưa ghi gì, dù lỗi bên trong là gì. */
class UnreadError extends Error {
  constructor(reason: string) {
    super(`Chưa lưu. ${reason}`);
  }
}

async function readStaff(id: string): Promise<Staff> {
  const { staff } = await ok(api.GET("/v1/staff")).catch((err: Error) => {
    throw new UnreadError(err.message);
  });
  const person = staff.find((p) => p.id === id);
  if (!person) throw new UnreadError("Không còn nhân viên này trên máy chủ.");
  return person;
}

export const patchStaff = (id: string, body: Schemas["StaffUpdate"]): Promise<Staff> =>
  ok(api.PATCH("/v1/staff/{id}", { params: { path: { id } }, body }));

/**
 * Gửi các trường đã sửa của `id`: nhân viên không có `version`, nên gửi cả form sẽ ghi đè thay đổi của quản lý khác.
 *
 * Vai trò được gửi cả danh sách, nên phải đọc lại ngay trước khi ghi rồi chỉ áp các ô người dùng đã đổi. Dùng danh sách
 * trên màn thì một quyền vừa bị thu hồi sẽ được cấp lại. Đọc lỗi thì không ghi.
 */
export async function updateStaff(id: string, body: { display_name?: string }, edits: RoleEdits): Promise<Staff> {
  if (edits.add.length + edits.remove.length === 0) return patchStaff(id, body);
  const now = await readStaff(id);
  const want = applyEdits(edits, now.roles);
  if (want.length === 0) {
    throw new ApiError("invalid_request", "Người khác vừa bỏ các vai trò còn lại. Hãy chọn lại vai trò.", 400, "roles");
  }
  if (!sameRoles(want, now.roles)) return patchStaff(id, { ...body, roles: want });
  // Người khác vừa làm đúng việc này.
  return body.display_name === undefined ? now : patchStaff(id, body);
}
