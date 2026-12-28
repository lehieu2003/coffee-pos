import { RouterProvider } from "@tanstack/react-router";
import { Screens } from "./screensContext";
import { createShell } from "./createShell";

/** Khung app sau khi đăng nhập: danh sách màn hình, người dùng, trạng thái kết nối và lời báo. */
export function Shell({ shell }: { shell: ReturnType<typeof createShell> }) {
  return (
    <Screens value={shell.screens}>
      <RouterProvider router={shell.router} />
    </Screens>
  );
}
