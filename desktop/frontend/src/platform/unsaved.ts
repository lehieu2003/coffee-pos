import { useEffect, useId, useSyncExternalStore } from "react";
import { events, Window } from "@/generated/mygo";
import { getSession } from "./session";

/** Câu hỏi trước khi bỏ nội dung chưa lưu. */
export interface Question {
  /** Có tên đối tượng, như "Bỏ thay đổi của Bạc xỉu?". */
  title: string;
  /** Điều sẽ mất. */
  message: string;
  /** Chữ trên nút đồng ý. */
  action: string;
}

const defaults: Question = {
  title: "Bỏ thay đổi?",
  message: "Nội dung chưa lưu sẽ mất.",
  action: "Bỏ thay đổi",
};

/** Câu hỏi khi rời form trong lúc đang gửi: nội dung có thể đã được ghi. */
export const leavingWhileSaving: Question = {
  title: "Rời đi khi đang lưu?",
  message: "Rời đi lúc này thì không biết đã lưu được chưa.",
  action: "Vẫn rời đi",
};

interface Asking {
  question: Question;
  leave: () => void;
  stay: () => void;
}

const declared = new Map<string, Question>();
const listeners = new Set<() => void>();
let asking: Asking | null = null;
let told = false;
let telling: Promise<unknown> = Promise.resolve();

const current = (): Question | undefined => [...declared.values()].at(-1);

function notify(): void {
  for (const listener of [...listeners]) listener();
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/** Báo cho Go biết đóng cửa sổ có phải hỏi không. Go chạy các lời gọi song song, nên phải chờ lần trước xong. */
function tellWindow(): void {
  const now = declared.size > 0;
  if (now === told) return;
  told = now;
  telling = telling.then(() => Window.setUnsaved(now)).catch(() => {});
}

function declare(id: string, question: Question | null): void {
  if (question) declared.set(id, question);
  else declared.delete(id);
  tellWindow();
  // Câu đang hỏi không còn đúng, như khi vừa lưu xong hoặc màn vừa đóng.
  if (asking && current()?.title !== asking.question.title) answer(false);
  else notify();
}

/** Trả lời câu đang hỏi. */
export function answer(leave: boolean): void {
  const was = asking;
  asking = null;
  notify();
  if (leave) was?.leave();
  else was?.stay();
}

/**
 * Chạy `leave` ngay khi không có gì chưa lưu, hoặc sau khi người dùng đồng ý bỏ; người dùng ở lại thì chạy `stay`. Hết
 * phiên thì không hỏi, vì hộp hỏi sẽ nằm trên hộp đăng nhập lại.
 */
export function askUnsaved(leave: () => void, stay: () => void = () => {}): void {
  const question = current();
  if (!question || getSession().needs_login) {
    leave();
    return;
  }
  asking?.stay();
  asking = { question, leave, stay };
  notify();
}

/** Nghe việc đóng cửa sổ và thoát app. Gọi một lần, trước khi dựng app. */
export function watchClosing(): () => void {
  return events.closing.on(() => askUnsaved(() => void Window.leave()));
}

/**
 * Khai báo màn hình có nội dung chưa lưu. `dirty` là false khi không có, hoặc câu hỏi có tên đối tượng:
 *
 *     const leave = useUnsaved(dirty && `Bỏ thay đổi của ${name}?`);
 *
 * Đổi màn, đăng xuất, đóng cửa sổ và thoát app tự hỏi. Màn hình tự bỏ nội dung đó, như khi đóng form hoặc mở mục khác,
 * thì gọi hàm trả về: `leave(() => setEditing(null))`.
 */
export function useUnsaved(dirty: boolean | string | Partial<Question>): (leave: () => void) => void {
  const id = useId();
  const given = typeof dirty === "object" ? dirty : typeof dirty === "string" ? { title: dirty } : {};
  const { title, message, action } = { ...defaults, ...given };
  const unsaved = Boolean(dirty);
  useEffect(() => {
    declare(id, unsaved ? { title, message, action } : null);
  }, [id, unsaved, title, message, action]);
  useEffect(() => () => declare(id, null), [id]);
  return askUnsaved;
}

/** Câu đang hỏi, để `UnsavedDialog` hiện. */
export function useAsking(): Asking | null {
  return useSyncExternalStore(subscribe, () => asking);
}

/** Cho biết có nội dung chưa lưu không, kể cả khi phiên đã hết hạn. */
export function useHasUnsaved(): boolean {
  return useSyncExternalStore(subscribe, () => declared.size > 0);
}

/** Chỉ dành cho test. */
export function resetUnsaved(): void {
  declared.clear();
  listeners.clear();
  asking = null;
  told = false;
  telling = Promise.resolve();
}
