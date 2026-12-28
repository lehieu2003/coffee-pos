import { ApiError } from "@/platform/errors";
import { getSession } from "@/platform/session";
import { withoutCount } from "../model/draft";
import { isExpired, isRefused, newPending, type Operation, type Pending, type ShiftRequest } from "../model/request";
import type { Shift } from "../model/shift";
import { type Own, ownerKey } from "./parseWork";
import { post } from "./post";
import type { WorkFile } from "./workFile";

/** Kết quả một lần gửi. */
export type Outcome =
  /** Server đã ghi. `replay` là câu trả lời có thể của lần gửi trước, nên ca trong đó có thể đã cũ. */
  | { kind: "done"; operation: Operation; shift: Shift; replay: boolean }
  /** Chắc chắn chưa ghi, và khóa đã được bỏ. */
  | { kind: "refused"; operation: Operation; error: Error }
  /** Chưa rõ: khóa còn đó để gửi lại. */
  | { kind: "unclear"; operation: Operation; error: Error };

/** Tình trạng gửi của người đang dùng, chỉ ở trong bộ nhớ. */
export interface Sending {
  owner: string;
  visit: number;
  /** Lần gửi đầu tiên của khóa. */
  first: boolean;
  active: boolean;
  /** Lỗi của lần gửi vừa xong mà chưa rõ kết quả. */
  problem: ApiError | null;
  /** Ca vừa chốt, để người chốt xem kết quả: thu ngân không đọc lại được từ server. */
  closed: Shift | null;
}

/** Nói đúng rằng chưa có gì được gửi. */
const unsent = {
  notReady: "Chưa đọc được dữ liệu của ca trên máy này. Hãy thử lại.",
  pending: "Chưa rõ kết quả của lần gửi trước. Hãy gửi lại lần đó trước.",
  disk: "Không lưu được dữ liệu trên máy này nên chưa gửi gì. Hãy kiểm tra dung lượng ổ đĩa rồi thử lại.",
};

/** Phần còn lại sau khi server đã ghi `operation`. */
function afterDone({ draft }: Own, operation: Operation): Own {
  if (operation === "closeShift") return { pending: null, draft: null };
  if (operation === "countShift" && draft) return { pending: null, draft: { ...withoutCount(draft), counting: false } };
  return { pending: null, draft };
}

/** Ghi khóa xuống đĩa, gửi, và bỏ khóa khi đã biết chắc kết quả. Mỗi người chỉ có một việc ghi mỗi lúc. */
export class Sender {
  readonly #listeners = new Set<() => void>();
  #state: Sending | null = null;
  #running: Promise<Outcome> | null = null;

  constructor(readonly file: WorkFile) {}

  subscribe = (listener: () => void): (() => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  state = (): Sending | null => this.#state;

  async submit(owner: string, request: ShiftRequest): Promise<Outcome> {
    const { operation } = request;
    // Bấm hai lần thì cả hai nhận kết quả của lần đầu.
    if (this.#running && this.#isActive(owner)) return this.#running;
    const refuse = (message: string): Outcome => ({ kind: "refused", operation, error: new Error(message) });
    if (this.file.state().status !== "ready") return refuse(unsent.notReady);
    if (this.file.own(owner).pending) return refuse(unsent.pending);
    const pending = newPending(request);
    this.file.show(owner, { pending });
    return this.#start(owner, true, async () => {
      try {
        await this.file.write();
      } catch {
        this.file.put(owner, { pending: null });
        return refuse(unsent.disk);
      }
      return this.#send(owner, pending, true);
    });
  }

  /** Gửi lại đúng khóa và nội dung đã lưu. Null khi không có gì để gửi, hoặc khóa đã quá cũ. */
  async resend(owner: string): Promise<Outcome | null> {
    if (this.#running && this.#isActive(owner)) return this.#running;
    const { pending } = this.file.own(owner);
    if (!pending || isExpired(pending.at)) return null;
    return this.#start(owner, false, () => this.#send(owner, pending, false));
  }

  /** Người chốt đã xem xong kết quả. */
  dismissClosed(): void {
    if (!this.#state?.active) this.#set(null);
  }

  /** Người dùng đã xem lại ca và bỏ lần gửi chưa rõ. */
  drop(owner: string): void {
    if (this.#isActive(owner)) return;
    this.#set(null);
    const { draft } = this.file.own(owner);
    // Rời bước đếm, để người dùng thấy ca hiện tại trước khi ghi thêm. Số đã nhập còn đó.
    this.file.put(owner, { pending: null, draft: draft && { ...draft, counting: false } });
  }

  // Lần gửi của lượt dùng trước không bao giờ trả lời, xem `ready` trong platform/api.ts, nên không tính.
  #isActive(owner: string): boolean {
    const now = this.#state;
    return now !== null && now.active && now.owner === owner && now.visit === getSession().visit;
  }

  #start(owner: string, first: boolean, work: () => Promise<Outcome>): Promise<Outcome> {
    const state: Sending = { owner, visit: getSession().visit, first, active: true, problem: null, closed: null };
    this.#set(state);
    const running = work().then((outcome) => {
      const problem = outcome.kind === "unclear" && outcome.error instanceof ApiError ? outcome.error : null;
      const closed = outcome.kind === "done" && outcome.operation === "closeShift" ? outcome.shift : null;
      if (this.#state === state) this.#set({ ...state, active: false, problem, closed });
      return outcome;
    });
    this.#running = running;
    return running;
  }

  async #send(owner: string, pending: Pending, first: boolean): Promise<Outcome> {
    const { operation } = pending;
    // Server tính khóa theo nhân viên, nên gửi bằng tài khoản khác là ghi thêm một lần. Từ đây đến lúc `api` ghi lại lượt
    // dùng không có await nào, nên người dùng không đổi được ở giữa.
    const { server_url, staff } = getSession();
    if (ownerKey(server_url, staff?.id ?? "") !== owner) {
      return { kind: "unclear", operation, error: new Error("Người dùng đã đổi.") };
    }
    try {
      const shift = await post(pending);
      this.#finish(owner, pending, (own) => afterDone(own, operation));
      return { kind: "done", operation, shift, replay: !first };
    } catch (err) {
      const error = err as Error;
      if (!(error instanceof ApiError) || !isRefused(operation, error, first)) {
        return { kind: "unclear", operation, error };
      }
      this.#finish(owner, pending, (own) => ({ ...own, pending: null }));
      return { kind: "refused", operation, error };
    }
  }

  /** Chỉ đổi khi khóa đó còn là khóa hiện tại, vì trả lời có thể đến muộn. */
  #finish(owner: string, pending: Pending, next: (own: Own) => Own): void {
    const own = this.file.own(owner);
    if (own.pending?.key === pending.key) this.file.put(owner, next(own));
  }

  #set(state: Sending | null): void {
    this.#state = state;
    for (const listener of [...this.#listeners]) listener();
  }
}
