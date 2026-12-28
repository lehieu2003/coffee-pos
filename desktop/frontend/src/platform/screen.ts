import type { Icon } from "@phosphor-icons/react/dist/lib/types";
import type { ComponentType } from "react";
import type { Permission } from "./api";

/**
 * Một màn hình ở thanh bên. Mỗi màn nằm trong `src/features/<id>/screen.tsx` và export mặc định giá trị này; app tự tìm
 * thấy file, nên thêm màn không phải sửa file chung nào.
 */
export interface Screen {
  /** Trùng tên thư mục, và là đường dẫn của màn. */
  id: string;
  title: string;
  /** Quyền cần có để thấy màn; không nêu thì ai cũng thấy. */
  permission?: Permission;
  /** Vị trí ở thanh bên, nhỏ đứng trước; màn đầu tiên mở sẵn. Bảng số nằm ở MASTER.md, mục 5. */
  order: number;
  icon: Icon;
  component: ComponentType;
}
