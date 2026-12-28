import type { ComponentProps } from "react";
import { Empty } from "@/shared/ui/Empty";
import { LoadError } from "@/shared/ui/LoadError";
import { Loading } from "@/shared/ui/Loading";
import { Stale } from "@/shared/ui/Stale";
import type { useCatalog } from "../api/useCatalog";
import { ProductPane } from "./ProductPane";

interface ProductAreaProps extends Omit<ComponentProps<typeof ProductPane>, "catalog"> {
  menu: ReturnType<typeof useCatalog>;
  /** Người dùng được xem menu. */
  allowed: boolean;
  /** Khung bên phải đang mở, nên màn hẹp chỉ còn chỗ cho khung đó. */
  covered: boolean;
}

/** Phần bên trái của màn: menu, hoặc lý do chưa có menu. */
export function ProductArea({ menu, allowed, covered, ...pane }: ProductAreaProps) {
  const { catalog, failure, stale, retrying, retry } = menu;
  return (
    <div className={`flex min-w-0 grow basis-0 flex-col gap-12 p-16 ${covered ? "@max-split:hidden" : ""}`}>
      {!allowed && <Empty text="Tài khoản này không được xem menu nên không thêm món được" />}
      {allowed && failure && <LoadError message={failure.message} onRetry={retry} />}
      {allowed && !catalog && !failure && <Loading />}
      {catalog && <ProductPane catalog={catalog} {...pane} />}
      {stale && <Stale busy={retrying} onRetry={retry} />}
    </div>
  );
}
