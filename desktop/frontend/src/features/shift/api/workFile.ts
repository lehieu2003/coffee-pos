import { Files } from "@/platform/files";
import { type Own, parsePeople, type People, writePeople } from "./parseWork";

const name = "shift";
const nothing: Own = { pending: null, draft: null };

export interface FileState {
  status: "loading" | "ready" | "failed";
  /** File cũ bị hỏng, nên việc dở trong đó không còn thấy. */
  damaged: boolean;
  /** Lần ghi gần nhất bị lỗi: thay đổi chỉ còn trong bộ nhớ. */
  unsaved: boolean;
  people: People;
}

/** File giữ khóa và số đang nhập của mọi người dùng máy này. Khóa và số đổi cùng lúc, vì mỗi lần ghi thay trọn file. */
export class WorkFile {
  readonly #listeners = new Set<() => void>();
  #state: FileState = { status: "loading", damaged: false, unsaved: false, people: {} };
  #opened = false;
  #running: Promise<void> = Promise.resolve();
  #next: Promise<void> | null = null;

  subscribe = (listener: () => void): (() => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  state = (): FileState => this.#state;

  /** Đọc file ở lần gọi đầu tiên. */
  open(): void {
    if (this.#opened) return;
    this.#opened = true;
    void this.#load();
  }

  /** Đọc lại sau khi đọc lỗi. */
  retry(): void {
    if (this.#state.status === "failed") void this.#load();
  }

  own(owner: string): Own {
    return this.#state.people[owner] ?? nothing;
  }

  /** Đổi trong bộ nhớ mà chưa ghi. */
  show(owner: string, patch: Partial<Own>): void {
    const { [owner]: old = nothing, ...others } = this.#state.people;
    const own = { ...old, ...patch };
    this.#set({ people: own.pending || own.draft ? { ...others, [owner]: own } : others });
  }

  /** Đổi rồi ghi mà không chờ. Lỗi hiện ở `unsaved`, và lần ghi sau ghi lại tất cả. */
  put(owner: string, patch: Partial<Own>): void {
    this.show(owner, patch);
    void this.write().catch(() => {});
  }

  /** Xong khi nội dung lúc gọi, hoặc mới hơn, đã nằm trên đĩa. Các lần gọi trong lúc đang ghi được gộp vào một lần sau đó. */
  write(): Promise<void> {
    this.#next ??= this.#running
      .catch(() => {})
      .then(() => {
        this.#next = null;
        this.#running = this.#save();
        return this.#running;
      });
    return this.#next;
  }

  async #save(): Promise<void> {
    try {
      await Files.save(name, writePeople(this.#state.people));
    } catch (err) {
      this.#set({ unsaved: true });
      throw err;
    }
    if (this.#state.unsaved) this.#set({ unsaved: false });
  }

  async #load(): Promise<void> {
    this.#set({ status: "loading" });
    try {
      const content = await Files.load(name);
      const people = content === null ? {} : parsePeople(content);
      // Bản hỏng có thể chứa khóa chưa rõ kết quả, nên phải giữ được nó rồi mới ghi đè.
      if (!people) await Files.save(`${name}.broken-${Date.now()}`, JSON.stringify(content));
      this.#set({ status: "ready", people: people ?? {}, damaged: !people });
    } catch {
      this.#set({ status: "failed" });
    }
  }

  #set(patch: Partial<FileState>): void {
    this.#state = { ...this.#state, ...patch };
    for (const listener of [...this.#listeners]) listener();
  }
}
