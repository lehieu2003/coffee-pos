import { useMemo } from "react";
import { api, ok } from "@/platform/api";
import { useList } from "@/platform/useList";
import { buildCatalog } from "../model/catalog";
import { salesKeys } from "./queryKeys";

/** Menu đang bán. `allowed` là người dùng được xem menu; không được thì không gọi server và `catalog` luôn là null. */
export function useCatalog(allowed: boolean) {
  const { data, failure, stale, retrying, retry } = useList(salesKeys.menu(allowed), async (signal) =>
    allowed ? await ok(api.GET("/v1/menu", { signal })) : null,
  );
  const catalog = useMemo(() => (data ? buildCatalog(data) : null), [data]);
  return { catalog, failure, stale, retrying, retry };
}
