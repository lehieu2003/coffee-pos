import { expect } from "@playwright/test";
import type { components } from "../src/generated/api";
import type { Server } from "./server";

type Schemas = components["schemas"];

/** Toàn bộ nhân viên, vai trò, menu và nhật ký trong database. */
export const snapshot = (server: Server): Promise<string> =>
  server.sql(`SELECT json_build_object(
    'users', (SELECT json_agg(x ORDER BY id) FROM users x),
    'roles', (SELECT json_agg(x ORDER BY user_id, role) FROM user_roles x),
    'categories', (SELECT json_agg(x ORDER BY id) FROM categories x),
    'products', (SELECT json_agg(x ORDER BY id) FROM products x),
    'variants', (SELECT json_agg(x ORDER BY id) FROM product_variants x),
    'audit', (SELECT json_agg(x ORDER BY id) FROM audit_logs x))`);

/** Gọi thẳng API bằng token của barista, như một người bỏ qua giao diện. */
export async function refuseBarista(server: Server, token: string, product: string): Promise<void> {
  const ids = await server.json<{ product: string; category: string; staff: string; version: number }>(
    `SELECT json_build_object('product', p.id, 'category', category_id, 'version', version,
      'staff', (SELECT id FROM users WHERE username = 'lan')) FROM products p`,
  );
  const common = { category_id: ids.category, description: "", position: 0, active: true, modifier_group_ids: [] };
  const update: Schemas["ProductUpdate"] = {
    ...common,
    name: product,
    version: ids.version,
    variants: [{ name: "M", price: 1000, position: 0, active: true }],
  };
  const create: Schemas["ProductCreate"] = {
    ...common,
    name: "Món lạ",
    variants: [{ name: "M", price: 1000, position: 0, active: true }],
  };
  const promote: Schemas["StaffUpdate"] = { roles: ["manager"] };
  const attempts: [string, string, string, object?][] = [
    ["đổi giá", "PUT", `/v1/products/${ids.product}`, update],
    ["thêm món", "POST", "/v1/products", create],
    ["xem nhân viên", "GET", "/v1/staff"],
    ["tự lên quản lý", "PATCH", `/v1/staff/${ids.staff}`, promote],
  ];
  const before = await snapshot(server);
  for (const [what, method, path, body] of attempts) {
    const response = await fetch(server.url + path, {
      method,
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      body: body && JSON.stringify(body),
    });
    const { code } = (await response.json()) as Schemas["Error"];
    expect([response.status, code], what).toEqual([403, "forbidden"]);
  }
  expect(await snapshot(server), "yêu cầu bị từ chối vẫn đổi dữ liệu").toBe(before);
}

/** Đối chiếu cả nhật ký, nên việc bị từ chối hoặc chưa gửi được mà có dòng nhật ký cũng là lỗi. */
export async function checkAudit(server: Server, product: string, secrets: string[]): Promise<void> {
  const rows = await server.json<[string, string, string | null, string | null][]>(
    `SELECT json_agg(json_build_array(coalesce(u.username, 'lệnh trên server'), a.action,
      CASE a.action
        WHEN 'product.update' THEN a.before #>> '{variants,0,price}'
        WHEN 'product.availability' THEN a.before ->> 'sold_out'
        WHEN 'staff.update' THEN concat_ws(' ', a.before ->> 'username', a.before ->> 'roles', a.before ->> 'active') END,
      CASE a.action
        WHEN 'product.update' THEN a.after #>> '{variants,0,price}'
        WHEN 'product.availability' THEN a.after ->> 'sold_out'
        WHEN 'staff.update' THEN concat_ws(' ', a.after ->> 'username', a.after ->> 'roles', a.after ->> 'active')
        WHEN 'staff.create' THEN concat_ws(' ', a.after ->> 'username', a.after ->> 'roles')
        ELSE a.after ->> 'name' END) ORDER BY a.created_at, a.id)
      FROM audit_logs a LEFT JOIN users u ON u.id = a.actor_id`,
  );
  expect(rows).toEqual([
    ["lệnh trên server", "staff.create", null, 'chuquan ["manager"]'],
    ["chuquan", "category.create", null, "Cà phê"],
    ["chuquan", "product.create", null, product],
    ["chuquan", "staff.create", null, 'lan ["barista"]'],
    ["chuquan", "staff.create", null, 'hoa ["manager"]'],
    ["lan", "product.availability", "false", "true"],
    ["chuquan", "product.update", "35000", "39000"],
    ["lan", "product.availability", "true", "false"],
    ["chuquan", "staff.update", 'hoa ["manager"] true', 'hoa ["cashier"] true'],
    ["chuquan", "staff.update", 'lan ["barista"] true', 'lan ["barista"] false'],
  ]);

  const text = await server.sql("SELECT string_agg(a::text, ' ') FROM audit_logs a");
  for (const secret of [...secrets, "argon2", "password"]) expect(text).not.toContain(secret);
  const untraced = "SELECT count(*) FROM audit_logs WHERE actor_id IS NOT NULL AND request_id IS NULL";
  expect(await server.sql(untraced), "dòng nhật ký không có mã yêu cầu").toBe("0");
  for (const query of ["DELETE FROM audit_logs", "UPDATE audit_logs SET action = 'x'"]) {
    await expect(server.sql(query), query).rejects.toThrow();
  }
}

/** Log của server có yêu cầu đăng nhập, và không có bí mật nào. */
export function checkLogs(logs: string, secrets: string[]): void {
  expect(logs).toContain('"path":"/v1/auth/login"');
  // So đúng sai thay cho in ra, để test lỗi không in cả log và bí mật.
  expect(secrets.map((secret) => logs.includes(secret))).toEqual(secrets.map(() => false));
}
