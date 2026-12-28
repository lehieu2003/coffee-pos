import { type QueryKey, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { isForbidden, isUnclear } from "./errors";
import { getSession, useSession } from "./session";

/** Thời gian chờ trước khi tự tải lại, tính từ lúc lần tải trước bị lỗi. */
const reloadEvery = 5000;

/**
 * Dữ liệu của một màn có danh sách. Đã có dữ liệu thì dữ liệu đó còn hiện trong lúc tải và khi tải lỗi. Tải lỗi thì tự
 * tải lại, trừ khi mất mạng (app tải lại lúc có mạng) hoặc không có quyền. Lỗi được giữ riêng ngoài `useQuery`, vì tự
 * tải lại không được xóa lời báo và nút "Thử lại" đang có focus, và đưa kết quả vừa lưu vào danh sách không có nghĩa là
 * danh sách đã mới.
 */
export function useList<T>(queryKey: QueryKey, load: (signal: AbortSignal) => Promise<T>) {
  const client = useQueryClient();
  const { online } = useSession();
  const [problem, setProblem] = useState<Error | null>(null);
  const [asked, setAsked] = useState(false);
  const waiting = problem !== null && online && !isForbidden(problem);
  const { data, refetch } = useQuery({
    queryKey,
    queryFn: async ({ signal }) => {
      // Lần tải đã bị một lần mới hơn thay thì không báo gì nữa.
      const finish = (failure: Error | null) => {
        if (signal.aborted) return;
        setProblem(failure);
        setAsked(false);
      };
      try {
        const loaded = await load(signal);
        finish(null);
        return loaded;
      } catch (err) {
        finish(err as Error);
        throw err;
      }
    },
    // Mỗi lần mở màn đều đọc lại từ server.
    gcTime: 0,
    refetchInterval: ({ state }) => waiting && state.fetchStatus === "idle" && reloadEvery,
    refetchIntervalInBackground: true,
  });

  /** Bỏ lần tải đang chạy và tải lại. Trả về dữ liệu mới, hoặc ném lỗi. */
  const fetchLatest = async (): Promise<T> => {
    // Chưa có dữ liệu thì refetch dùng lại lần đang chạy, nên phải tự bỏ nó.
    if (client.getQueryData(queryKey) === undefined) await client.cancelQueries({ queryKey }, { silent: true });
    const result = await refetch({ throwOnError: true });
    return result.data as T;
  };
  const reload = () => void fetchLatest().catch(() => {});

  return {
    data,
    /** Lỗi của lần tải đầu tiên. */
    failure: data === undefined ? problem : null,
    /** Dữ liệu đang hiện có thể đã cũ. */
    stale: data !== undefined && problem !== null,
    /** Người dùng đã bấm "Thử lại" dưới danh sách và đang chờ. */
    retrying: asked,
    fetchLatest,
    reload,
    /** Người dùng bấm "Thử lại". */
    retry: () => {
      if (data === undefined) setProblem(null);
      else setAsked(true);
      reload();
    },
    /** Đọc lại sau khi một việc ghi bị lỗi `err`. Đang mất mạng thì chờ có mạng lại, không gọi vô ích. */
    recover: (err: Error) => {
      if (isUnclear(err) && !getSession().online) setProblem(err);
      else reload();
    },
    /** Dữ liệu mới nhất, dùng trong handler và sau khi hỏi người dùng. */
    peek: () => client.getQueryData<T>(queryKey),
    /** Đưa kết quả của một lần lưu vào danh sách, để danh sách đúng cả khi lần tải lại sau đó bị lỗi. */
    change: (edit: (now: T) => T) => client.setQueryData<T>(queryKey, (now) => now && edit(now)),
  };
}
