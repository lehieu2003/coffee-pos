import { useCallback, useEffect, useState, useSyncExternalStore } from "react";
import { useSession } from "@/platform/session";
import type { Draft } from "../model/draft";
import { isExpired, type ShiftRequest } from "../model/request";
import { ownerKey } from "./parseWork";
import { Sender } from "./sender";
import { WorkFile } from "./workFile";

const open = () => new Sender(new WorkFile());
let opened = open();

/**
 * Việc dở của người đang dùng app với máy chủ đang dùng: khóa của lần gửi chưa rõ kết quả, và số đang đếm. Cả hai nằm trên
 * đĩa, nên còn nguyên khi tắt app. Không tự gửi lại: lần trước chưa ghi thì gửi lại là ghi ngay lúc này.
 */
export function useShiftWork() {
  const [sender] = useState(() => opened);
  const { file } = sender;
  useEffect(() => file.open(), [file]);
  const { server_url, staff, visit } = useSession();
  const owner = ownerKey(server_url, staff?.id ?? "");
  const { status, damaged, unsaved, people } = useSyncExternalStore(file.subscribe, file.state);
  const state = useSyncExternalStore(sender.subscribe, sender.state);
  const mine = state?.owner === owner && state.visit === visit ? state : null;
  const pending = people[owner]?.pending ?? null;
  const busy = mine?.active ?? false;
  const expired = pending !== null && isExpired(pending.at);
  const answered = mine?.problem && !["offline", "unavailable"].includes(mine.problem.code);
  return {
    status,
    damaged,
    unsaved,
    /** Đang gửi. */
    busy,
    /** Lần gửi chưa rõ đã được ghi hay chưa; null trong lúc gửi lần đầu. */
    uncertain: pending && !(busy && mine?.first) ? pending : null,
    /** Lỗi của lần gửi đó, null khi vừa mở lại app. */
    problem: mine?.problem ?? null,
    expired,
    /** Gửi lại không giúp được nữa, nên cho người dùng tự xem lại rồi bỏ. */
    droppable: expired || Boolean(answered && !mine?.first),
    closed: mine?.closed ?? null,
    dismissClosed: () => sender.dismissClosed(),
    draft: people[owner]?.draft ?? null,
    setDraft: useCallback((draft: Draft) => file.put(owner, { draft }), [file, owner]),
    submit: (request: ShiftRequest) => sender.submit(owner, request),
    resend: () => sender.resend(owner),
    drop: () => sender.drop(owner),
    /** Đọc lại file sau khi đọc lỗi. */
    retry: () => file.retry(),
  };
}

export type ShiftWork = ReturnType<typeof useShiftWork>;

/** Chỉ dành cho test: quên mọi thứ trong bộ nhớ, như khi tắt app. */
export function resetShiftWork(): void {
  opened = open();
}
