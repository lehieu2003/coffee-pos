import { api, ok } from "@/platform/api";
import type { Product } from "../model/menu";
import type { PhotoChange } from "../model/photo";

/** Gửi thay đổi ảnh của món, theo đúng `version` của món vừa lưu. */
export function savePhoto({ id, version }: Product, change: NonNullable<PhotoChange>): Promise<Product> {
  const params = { path: { id }, query: { version } };
  if (change === "remove") return ok(api.DELETE("/v1/products/{id}/image", { params }));
  return ok(
    api.PUT("/v1/products/{id}/image", {
      params,
      // Kiểu sinh ra cho nội dung nhị phân là string.
      body: change as unknown as string,
      bodySerializer: (body) => body,
      headers: { "Content-Type": change.type || "application/octet-stream" },
    }),
  );
}
