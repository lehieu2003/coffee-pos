import type { ReactNode } from "react";

/**
 * Màn có danh sách bên trái và khung chi tiết bên phải. Cửa sổ hẹp hoặc chữ to thì khung che danh sách, và danh sách cuộn
 * cả trang thay vì cuộn riêng bảng, để phần nào cũng tới được.
 */
export function Page({ detail, children }: { detail?: ReactNode; children: ReactNode }) {
  return (
    <div className="@container flex h-full w-full">
      <div
        className={`flex min-w-0 grow basis-0 flex-col gap-16 p-24 @max-split:overflow-y-auto ${detail ? "@max-split:hidden" : ""}`}
      >
        {children}
      </div>
      {detail}
    </div>
  );
}
