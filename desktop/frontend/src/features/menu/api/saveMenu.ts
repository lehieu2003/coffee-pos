import { api, ok, type Schemas } from "@/platform/api";
import type { Category, Group, Product } from "../model/menu";

/** Thêm mới khi `item` là null, không thì sửa đúng `version` đang có trong form. */
export function saveProduct(item: Product | null, body: Schemas["ProductCreate"]): Promise<Product> {
  if (!item) return ok(api.POST("/v1/products", { body }));
  const { id, version } = item;
  return ok(api.PUT("/v1/products/{id}", { params: { path: { id } }, body: { ...body, version } }));
}

export function saveGroup(item: Group | null, body: Schemas["ModifierGroupCreate"]): Promise<Group> {
  if (!item) return ok(api.POST("/v1/modifier-groups", { body }));
  const { id, version } = item;
  return ok(api.PUT("/v1/modifier-groups/{id}", { params: { path: { id } }, body: { ...body, version } }));
}

export function saveCategory(item: Category | null, body: Schemas["CategoryCreate"]): Promise<Category> {
  if (!item) return ok(api.POST("/v1/categories", { body }));
  const { id, version } = item;
  return ok(api.PUT("/v1/categories/{id}", { params: { path: { id } }, body: { ...body, version } }));
}
