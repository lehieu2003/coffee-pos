import { useQueryClient, type Query, type QueryClient, type QueryKey } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { events } from "@/generated/mygo";
import type { Schemas } from "./api";
import { isForbidden } from "./errors";
import { getSession } from "./session";

/** Nhóm dữ liệu mà server báo khi có thay đổi. */
export type Topic = Schemas["ChangeTopic"];

/** Những truy vấn đã hẹn đọc thêm một lần khi lần đang chạy xong. */
const again = new WeakSet<Query>();

/**
 * Đọc lại một truy vấn đang hiện. Lần đang chạy có thể đã đọc trước thay đổi, nên chờ nó xong rồi đọc thêm một lần; hủy nó
 * thì thay đổi đến dồn dập sẽ làm không lần nào kịp xong.
 */
async function reload(client: QueryClient, query: Query): Promise<void> {
  const only = { predicate: (other: Query) => other === query };
  if (query.state.fetchStatus !== "idle") {
    if (again.has(query)) return;
    again.add(query);
    await client.refetchQueries(only, { cancelRefetch: false });
    again.delete(query);
  }
  if (query.isActive() && !isForbidden(query.state.error)) await client.refetchQueries(only, { cancelRefetch: false });
}

/**
 * Tải lại truy vấn khi server báo dữ liệu vừa đổi, từ máy này hay máy khác. Mỗi nhóm đi với phần đầu `queryKey` của những
 * truy vấn cần đọc lại:
 *
 *     useChanges({ orders: ["orders"], settings: ["settings"] });
 *
 * Chỉ đọc lại truy vấn đang hiện; dữ liệu cũ vẫn còn trong lúc đọc và khi đọc lỗi. Hook không đụng đến state của màn hình,
 * nên form phải giữ nội dung đang gõ trong state riêng, không chép lại từ truy vấn mỗi khi nó đổi.
 *
 * Luồng báo bị đứt rồi nối lại thì mọi nhóm được báo một lần, nên màn hình không phải tự hẹn giờ tải lại. Server gộp các
 * thay đổi, và mỗi nhóm được báo nhiều nhất một lần mỗi 300 ms.
 */
export function useChanges(keys: Partial<Record<Topic, QueryKey>>): void {
  const client = useQueryClient();
  const latest = useRef(keys);
  useEffect(() => {
    latest.current = keys;
  });
  useEffect(
    () =>
      events.changed.on(({ topics, visit }) => {
        // Lời báo của người dùng trước có thể đến muộn.
        if (visit !== getSession().visit) return;
        const found = new Set<Query>();
        for (const topic of topics) {
          const queryKey = latest.current[topic as Topic];
          if (!queryKey) continue;
          for (const query of client.getQueryCache().findAll({ queryKey, type: "active" })) found.add(query);
        }
        for (const query of found) void reload(client, query);
      }),
    [client],
  );
}
