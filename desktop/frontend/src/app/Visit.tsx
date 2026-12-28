import { QueryClientProvider } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { createQueryClient } from "@/platform/query";
import type { Screen } from "@/platform/screen";
import { useSession } from "@/platform/session";
import { resetToasts } from "@/shared/ui/toast";
import { createShell } from "./createShell";
import { Shell } from "./Shell";

/** Một lượt dùng: từ lúc đăng nhập đến khi đăng xuất hoặc người khác đăng nhập. */
export function Visit({ screens }: { screens: Screen[] }) {
  const { online } = useSession();
  const [shell] = useState(() => createShell(screens));
  const [queries] = useState(createQueryClient);

  const wasOnline = useRef(online);
  useEffect(() => {
    if (online && !wasOnline.current) void queries.invalidateQueries();
    wasOnline.current = online;
  }, [online, queries]);

  useEffect(
    () => () => {
      queries.clear();
      resetToasts();
    },
    [queries],
  );

  return (
    <QueryClientProvider client={queries}>
      <Shell shell={shell} />
    </QueryClientProvider>
  );
}
