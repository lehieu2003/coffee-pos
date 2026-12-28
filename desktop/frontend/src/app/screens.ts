import type { Screen } from "@/platform/screen";

/** Mọi màn hình của app, tìm theo `src/features/<id>/screen.tsx`. Thêm màn thì thêm thư mục, không sửa file này. */
export const screens: Screen[] = Object.values(
  import.meta.glob<Screen>("../features/*/screen.tsx", { eager: true, import: "default" }),
);
