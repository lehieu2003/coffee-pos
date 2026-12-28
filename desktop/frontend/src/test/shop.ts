import { http, HttpResponse } from "msw";
import type { Permission, Schemas } from "@/platform/api";
import { FakeHost } from "./host";
import { at, failure, handle } from "./server";
import { MenuStore } from "./shop-menu";
import { openShift, quoteOf } from "./shop-orders";
import { key, put, refuse } from "./shop-rules";

type Role = Schemas["Role"];

/** Một lần gọi API: mã trong đường dẫn nếu có, và nội dung gửi đi. */
export interface Call {
  op: string;
  id: string;
  body: unknown;
}

const permissionsOf = (roles: readonly Role[]): Permission[] => {
  const cashier: Permission[] = ["orders.sell", "orders.read", "shifts.operate"];
  if (roles.includes("manager")) return ["staff.manage", "menu.manage", "menu.availability", "menu.read", ...cashier];
  const extra: Permission[] = roles.includes("barista") ? ["menu.availability"] : [];
  return [...extra, "menu.read", ...(roles.includes("cashier") ? cashier : [])];
};

const permissionOf: Record<string, Permission> = {
  getMenu: "menu.read",
  createCategory: "menu.manage",
  updateCategory: "menu.manage",
  createProduct: "menu.manage",
  updateProduct: "menu.manage",
  setProductAvailability: "menu.availability",
  createModifierGroup: "menu.manage",
  updateModifierGroup: "menu.manage",
  setModifierAvailability: "menu.availability",
  listStaff: "staff.manage",
  createStaff: "staff.manage",
  updateStaff: "staff.manage",
  resetStaffPassword: "staff.manage",
  quoteOrder: "orders.sell",
  getCurrentShift: "shifts.operate",
};

/**
 * Server giả trong bộ nhớ cho test các màn. Nó giữ dữ liệu và theo các quy tắc của api/openapi.yaml mà màn hình dựa vào:
 * quyền, trùng tên, phiên bản, size và tùy chọn đã bỏ, quản lý cuối cùng, báo giá. Phần còn lại, như giới hạn độ dài, được
 * thử với server thật ở e2e/.
 */
export class Shop {
  menu = new MenuStore();
  staff: Schemas["Staff"][] = [];
  shift: Schemas["Shift"] | null = openShift();
  calls: Call[] = [];
  private failures = new Map<string, () => Response>();
  private lost = new Map<string, () => Response>();
  private holds = new Map<string, Promise<void>>();

  /** Thêm sẵn một nhân viên. Người có tên đăng nhập "lan" là người đang dùng app. */
  person(username: string, display_name: string, roles: Role[], active = true): Schemas["Staff"] {
    const added = { id: `id-${username}`, username, display_name, roles, permissions: permissionsOf(roles), active };
    this.staff.push(added);
    return added;
  }

  /** Quản lý khác đổi vai trò của một người. App chỉ biết khi đọc lại quyền. */
  setRoles(username: string, roles: Role[]): void {
    this.change(username, { roles, permissions: permissionsOf(roles) });
  }

  /** Quản lý khác khóa hoặc mở khóa một người. */
  setActive(username: string, active: boolean): void {
    this.change(username, { active });
  }

  rename(username: string, display_name: string): void {
    this.change(username, { display_name });
  }

  private change(username: string, patch: Partial<Schemas["Staff"]>): void {
    const person = this.staff.find((s) => s.username === username);
    if (!person) throw new Error(`không có nhân viên ${username}`);
    this.sync(Object.assign(person, patch));
  }

  /** Lần đọc lại quyền tới của app nhận dữ liệu này. */
  private sync(person: Schemas["Staff"]): void {
    const { accounts } = FakeHost.current;
    FakeHost.current.accounts = accounts.map((a) => (a.id === person.id ? { ...person } : a));
  }

  /** Mọi lần gọi `op` từ giờ trả lời bằng `answer`; null thì chạy bình thường lại. */
  fail(op: string, answer: (() => Response) | null): void {
    if (answer) this.failures.set(op, answer);
    else this.failures.delete(op);
  }

  /** Server làm xong việc rồi mới mất trả lời, một lần. */
  loseAnswer(op: string, answer: () => Response): void {
    this.lost.set(op, answer);
  }

  /** Giữ các lần gọi `op` chưa trả lời cho đến khi gọi hàm trả về. Lần đọc mang dữ liệu của lúc gọi. */
  hold(op: string): () => void {
    let release = () => {};
    const held = new Promise<void>((resolve) => (release = resolve));
    this.holds.set(op, held);
    return () => {
      if (this.holds.get(op) === held) this.holds.delete(op);
      release();
    };
  }

  of(op: string): Call[] {
    return this.calls.filter((call) => call.op === op);
  }

  private me() {
    return this.staff.find((s) => s.id === FakeHost.current.state.staff?.id);
  }

  /** Đưa server này vào MSW. */
  install(): this {
    type Method = "get" | "post" | "put" | "patch";
    const on = <B>(
      method: Method,
      path: string,
      op: string,
      reply: (body: B, id: string, query: URLSearchParams) => unknown,
    ) =>
      http[method](at(path), async ({ request, params }) => {
        const body = (method === "get" ? undefined : await request.json()) as B;
        const id = String(params.id ?? "");
        this.calls.push({ op, id, body });
        const run = () => reply(body, id, new URL(request.url).searchParams);
        const lost = this.lost.get(op);
        // Đọc dữ liệu trước khi chờ, để một lần tải bị giữ lại mang dữ liệu cũ như khi mạng chậm.
        const before = method === "get" ? this.answer(op, run) : null;
        await this.holds.get(op);
        const answer = before ?? this.answer(op, run);
        if (!lost) return answer;
        this.lost.delete(op);
        return lost();
      });
    handle(
      on("get", "/v1/menu", "getMenu", (_, __, query) => {
        const manages = this.me()?.permissions.includes("menu.manage") ?? true;
        return this.menu.shown(manages && query.get("include_inactive") === "true");
      }),
      on<Schemas["QuoteInput"]>("post", "/v1/orders/quote", "quoteOrder", ({ lines }) => quoteOf(this.menu, lines)),
      on("get", "/v1/shifts/current", "getCurrentShift", () => (this.shift ? { shift: this.shift } : {})),
      on<Schemas["CategoryUpdate"]>("post", "/v1/categories", "createCategory", (b) => this.menu.saveCategory(b, "")),
      on<Schemas["CategoryUpdate"]>("put", "/v1/categories/:id", "updateCategory", (b, id) =>
        this.menu.saveCategory(b, id),
      ),
      on<Schemas["ProductUpdate"]>("post", "/v1/products", "createProduct", (b) => this.menu.saveProduct(b, "")),
      on<Schemas["ProductUpdate"]>("put", "/v1/products/:id", "updateProduct", (b, id) => this.menu.saveProduct(b, id)),
      on<Schemas["Availability"]>("patch", "/v1/products/:id/availability", "setProductAvailability", (b, id) =>
        this.menu.setSoldOut(this.menu.products, id, b),
      ),
      on<Schemas["ModifierGroupUpdate"]>("post", "/v1/modifier-groups", "createModifierGroup", (b) =>
        this.menu.saveGroup(b, ""),
      ),
      on<Schemas["ModifierGroupUpdate"]>("put", "/v1/modifier-groups/:id", "updateModifierGroup", (b, id) =>
        this.menu.saveGroup(b, id),
      ),
      on<Schemas["Availability"]>("patch", "/v1/modifiers/:id/availability", "setModifierAvailability", (b, id) =>
        this.menu.setSoldOut(
          this.menu.modifier_groups.flatMap((g) => g.modifiers),
          id,
          b,
        ),
      ),
      on("get", "/v1/staff", "listStaff", () => ({
        staff: this.staff.toSorted((a, b) => a.display_name.localeCompare(b.display_name, "vi")),
      })),
      on<Schemas["StaffCreate"]>("post", "/v1/staff", "createStaff", (b) => {
        if (this.staff.some((s) => key(s.username) === key(b.username)))
          return refuse(409, "duplicate_name", "Tên đăng nhập đã có", "username");
        return this.person(b.username, b.display_name, [...b.roles]);
      }),
      on<Schemas["StaffUpdate"]>("patch", "/v1/staff/:id", "updateStaff", (b, id) => this.saveStaff(b, id)),
      on("post", "/v1/staff/:id/password", "resetStaffPassword", () => null),
      on("post", "/v1/me/password", "changeMyPassword", () => null),
    );
    return this;
  }

  private answer(op: string, reply: () => unknown): Response {
    const failed = this.failures.get(op);
    if (failed) return failed();
    const needed = permissionOf[op];
    const me = this.me();
    if (me && needed && !me.permissions.includes(needed)) {
      return failure(403, "forbidden", "Bạn không có quyền làm việc này.");
    }
    const result = reply();
    if (result instanceof Response) return result;
    if (result === null) return new HttpResponse(null, { status: 204 });
    return HttpResponse.json(structuredClone(result) as object);
  }

  private saveStaff(body: Schemas["StaffUpdate"], id: string) {
    const old = this.staff.find((s) => s.id === id);
    if (!old) return refuse(404, "not_found", "Không tìm thấy. Hãy tải lại.");
    const next = { ...old, ...body, permissions: permissionsOf(body.roles ?? old.roles) };
    const manages = (s: Schemas["Staff"]) => s.active && s.roles.includes("manager");
    if (manages(old) && !manages(next) && !this.staff.some((s) => s.id !== id && manages(s)))
      return refuse(409, "last_manager", "Không thể khóa hoặc bỏ vai trò của quản lý cuối cùng");
    this.sync(next);
    return put(this.staff, next);
  }
}
