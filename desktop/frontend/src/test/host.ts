import type { Runtime } from "mygo-runtime";
import type { Result, Staff, State } from "@/generated/mygo";
import type { Permission } from "@/platform/api";

/** Một nhân viên thử có các quyền `permissions`. */
export function staff(username: string, permissions: Permission[] = ["menu.read"], display_name = username): Staff {
  return { id: `id-${username}`, username, display_name, roles: ["cashier"], permissions };
}

/** Thay phần Go trong test: giữ phiên, file trên máy và việc đóng cửa sổ như package bridge. */
export class FakeHost {
  static current: FakeHost;

  state: State = {
    seq: 1,
    server_url: "https://pos.example",
    version: "0.1.0",
    starting: false,
    staff: null,
    visit: 1,
    needs_login: false,
    online: true,
    required_version: "",
  };
  /** Phiên còn dùng được. */
  live = false;
  /** Người đăng nhập được, với mật khẩu "dung". */
  accounts: Staff[] = [];
  files = new Map<string, string>();
  unsaved = false;
  /** Số lần trang đồng ý cho đóng cửa sổ. */
  left = 0;
  /** Tên các hàm Go đã được gọi. */
  calls: string[] = [];
  /** Thay một hàm Go cho riêng test này. */
  override: Record<string, (...args: never[]) => unknown> = {};

  private listeners = new Map<string, Set<(payload: unknown) => void>>();

  install(): this {
    FakeHost.current = this;
    window.mygo = {
      platform: "win32",
      callWith: (method: string, args: unknown[]) => this.call(method, args),
      call: (method: string, ...args: unknown[]) => this.call(method, args),
      on: (name: string, listener: (payload: unknown) => void) => {
        const set = this.listeners.get(name) ?? new Set();
        this.listeners.set(name, set.add(listener));
        return () => set.delete(listener);
      },
    } as unknown as Runtime;
    return this;
  }

  emit(name: string, payload: unknown): void {
    for (const listener of this.listeners.get(name) ?? []) listener(structuredClone(payload));
  }

  /** Đổi trạng thái và báo cho trang, như bridge. */
  set(patch: Partial<State>): State {
    this.state = { ...this.state, ...patch, seq: this.state.seq + 1 };
    this.emit("session", this.state);
    return this.state;
  }

  /** Server báo các nhóm dữ liệu vừa đổi, như khi máy khác vừa ghi. Mặc định là cho lượt đang dùng. */
  change(topics: string[], visit = this.state.visit): void {
    this.emit("changed", { topics, visit });
  }

  signIn(person: Staff): State {
    this.live = true;
    const visit = this.state.staff?.id === person.id ? this.state.visit : this.state.visit + 1;
    return this.set({ staff: person, needs_login: false, starting: false, visit });
  }

  expire(): void {
    this.live = false;
    this.set({ needs_login: true });
  }

  /** Người dùng bấm nút đóng cửa sổ. Trả về true khi cửa sổ đóng ngay. */
  close(): boolean {
    if (this.unsaved) this.emit("closing", true);
    return !this.unsaved;
  }

  private async call(method: string, args: unknown[]): Promise<unknown> {
    this.calls.push(method);
    const custom = this.override[method];
    const run = custom ?? this.methods[method];
    if (!run) throw new Error(`FakeHost không có ${method}`);
    return structuredClone(await run(...(args as never[])));
  }

  private methods: Record<string, (...args: never[]) => unknown> = {
    "Session.State": () => this.state,
    "Session.Login": (username: string, password: string): Result => {
      const person = this.accounts.find((a) => a.username === username.trim());
      if (!person || password !== "dung") {
        const message = "Tên đăng nhập hoặc mật khẩu không đúng.";
        return { state: this.state, error: { code: "invalid_credentials", message } };
      }
      return { state: this.signIn(person), error: null };
    },
    "Session.Logout": () => {
      this.live = false;
      return this.set({ staff: null, needs_login: false, visit: this.state.visit + 1 });
    },
    "Session.Refresh": () => {
      if (!this.live) return this.state;
      const person = this.accounts.find((a) => a.id === this.state.staff?.id);
      return person ? this.set({ staff: person }) : this.state;
    },
    "Session.SetServer": (server_url: string): Result => ({
      state: this.set({ server_url, staff: null, visit: this.state.visit + 1 }),
      error: null,
    }),
    "Session.SetTyping": () => null,
    "Files.Load": (name: string) => this.files.get(name) ?? null,
    "Files.Save": (name: string, content: string) => void this.files.set(name, content),
    "Window.SetUnsaved": (unsaved: boolean) => void (this.unsaved = unsaved),
    "Window.Leave": () => void this.left++,
  };
}
