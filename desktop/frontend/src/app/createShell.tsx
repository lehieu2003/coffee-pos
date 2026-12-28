import { createMemoryHistory, createRootRoute, createRoute, createRouter } from "@tanstack/react-router";
import type { Screen } from "@/platform/screen";
import { Frame } from "./Frame";

/** Tạo khung app cho một lượt dùng, với mỗi màn là một đường dẫn `/<id>`. */
export function createShell(screens: Screen[]) {
  const sorted = [...screens].sort((a, b) => a.order - b.order);
  const root = createRootRoute({ component: Frame });
  const routes = sorted.map(({ id, component: View }) =>
    createRoute({ getParentRoute: () => root, path: `/${id}`, component: () => <View /> }),
  );
  const router = createRouter({
    routeTree: root.addChildren(routes),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    defaultNotFoundComponent: () => null,
    // Lỗi của màn được ErrorBoundary trong Frame giữ.
    defaultErrorComponent: ({ error }) => {
      throw error;
    },
  });
  return { router, screens: sorted };
}
