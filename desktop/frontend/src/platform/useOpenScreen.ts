import { useRouter } from "@tanstack/react-router";
import { useCallback } from "react";
import type { Permission } from "./api";
import { useSession } from "./session";

/**
 * Lối đến một màn khác của app. Trả về hàm mở màn `id`, hoặc undefined khi app không có màn đó hay người dùng không có
 * `permission` của nó, để màn hình không hiện nút dẫn đến chỗ trống.
 */
export function useOpenScreen() {
  const router = useRouter();
  const { can } = useSession();
  return useCallback(
    (id: string, permission: Permission): (() => void) | undefined => {
      if (!(`/${id}` in router.routesByPath) || !can(permission)) return undefined;
      return () => void router.navigate({ to: `/${id}` });
    },
    [router, can],
  );
}
