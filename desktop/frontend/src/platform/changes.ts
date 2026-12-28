import { useQueryClient, type Query, type QueryClient, type QueryKey } from "@tanstack/react-query";
import { type RefObject, useEffect, useRef } from "react";
import { events } from "@/generated/mygo";
import type { Schemas } from "./api";
import { isForbidden } from "./errors";
import { getSession } from "./session";

/** Nhóm dữ liệu mà server báo khi có thay đổi. */
export type Topic = Schemas["ChangeTopic"];

type Keys = Partial<Record<Topic, QueryKey>>;

/** Những truy vấn đang chờ lần đọc hiện tại xong để đọc thêm một lần. */
const again = new WeakSet<Query>();

/**
 * Đánh dấu một truy vấn là cũ, và đọc lại nếu nó đang hiện; truy vấn đang ẩn thì được đọc khi mở lại. Lần đang chạy có
 * thể đã đọc trước thay đổi, nên chờ nó xong rồi mới đọc thêm một lần; hủy nó thì thay đổi đến dồn dập sẽ làm không lần
 * nào kịp xong.
 */
async function reload(client: QueryClient, query: Query): Promise<void> {
  if (query.state.fetchStatus !== "idle") {
    if (again.has(query)) return;
    again.add(query);
    await query.promise?.catch(() => {});
    again.delete(query);
  }
  query.invalidate();
  if (!query.isActive() || isForbidden(query.state.error)) return;
  await client.refetchQueries({ predicate: (other) => other === query }, { cancelRefetch: false });
}

interface Listener {
  hooks: Set<RefObject<Keys>>;
  stop: () => void;
}

/** Mọi hook trên một QueryClient dùng chung một bộ nghe, để một lời báo chỉ đọc mỗi truy vấn một lần. */
const listeners = new WeakMap<QueryClient, Listener>();

function start(client: QueryClient): Listener {
  const hooks: Listener["hooks"] = new Set();
  const stop = events.changed.on(({ topics, visit }) => {
    // Lời báo của người dùng trước có thể đến muộn.
    if (visit !== getSession().visit) return;
    const found = new Set<Query>();
    for (const { current } of hooks) {
      for (const topic of topics) {
        const queryKey = current[topic as Topic];
        if (queryKey) for (const query of client.getQueryCache().findAll({ queryKey })) found.add(query);
      }
    }
    for (const query of found) void reload(client, query);
  });
  return { hooks, stop };
}

function listen(client: QueryClient, keys: RefObject<Keys>): () => void {
  const listener = listeners.get(client) ?? start(client);
  listeners.set(client, listener);
  listener.hooks.add(keys);
  return () => {
    listener.hooks.delete(keys);
    if (listener.hooks.size > 0) return;
    listener.stop();
    listeners.delete(client);
  };
}

/**
 * Tải lại truy vấn khi server báo dữ liệu vừa đổi, từ máy này hay máy khác. Mỗi nhóm đi với phần đầu `queryKey` của những
 * truy vấn cần đọc lại, lấy từ `api/queryKeys.ts` của tính năng:
 *
 *     useChanges({ menu: menuKeys.all });
 *
 * Truy vấn đang hiện được đọc lại ngay; truy vấn đang ẩn được đọc lại khi mở. Dữ liệu cũ vẫn còn trong lúc đọc và khi đọc
 * lỗi. Nhiều hook cùng khóa thì mỗi truy vấn vẫn chỉ được đọc một lần. Hook không đụng đến state của màn hình, nên form
 * phải giữ nội dung đang gõ trong state riêng, không chép lại từ truy vấn mỗi khi nó đổi.
 *
 * Luồng báo bị đứt rồi nối lại thì mọi nhóm được báo một lần, nên màn hình không phải tự hẹn giờ tải lại. Server gộp các
 * thay đổi, và mỗi nhóm được báo nhiều nhất một lần mỗi 300 ms.
 */
export function useChanges(keys: Keys): void {
  const client = useQueryClient();
  const latest = useRef(keys);
  useEffect(() => {
    latest.current = keys;
  });
  useEffect(() => listen(client, latest), [client]);
}
