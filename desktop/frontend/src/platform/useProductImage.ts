import { useQuery } from "@tanstack/react-query";
import { api, ok } from "./api";
import { ApiError, isForbidden } from "./errors";
import { useSession } from "./session";

const retryEvery = 10_000;

const gone = (err: Error | null) => isForbidden(err) || (err instanceof ApiError && err.code === "not_found");

/**
 * Nội dung của ảnh `id`. Nội dung của một mã không bao giờ đổi, nên chỉ tải một lần; phần Go giữ ảnh trên máy này. Tải lỗi
 * thì tự thử lại khi có mạng, trừ khi ảnh không còn: khi đó menu mới sẽ mang mã khác.
 */
export function useProductImage(id: string | undefined, wanted: boolean): Blob | undefined {
  const { online } = useSession();
  const { data } = useQuery({
    queryKey: ["product-image", id],
    queryFn: ({ signal }): Promise<Blob> =>
      // Kiểu sinh ra cho nội dung nhị phân là string.
      ok(
        api.GET("/v1/product-images/{id}", { params: { path: { id: id ?? "" } }, parseAs: "blob", signal }),
      ) as Promise<unknown> as Promise<Blob>,
    enabled: wanted && id !== undefined,
    staleTime: Infinity,
    refetchInterval: ({ state }) => online && state.status === "error" && !gone(state.error) && retryEvery,
  });
  return data;
}
