import { http, HttpResponse } from "msw";
import type { Schemas } from "@/platform/api";
import type { ErrorCode } from "@/platform/errors";
import { FakeHost } from "./host";
import { at, failure, handle, offline } from "./server";

type Shift = Schemas["Shift"];

/** Một việc ghi mà server nhận được. */
export interface Write {
  op: string;
  key: string;
  /** Nguyên văn nội dung. */
  text: string;
}

const refusal = (status: number, code: ErrorCode, message: string, field?: string) => ({
  status,
  code,
  message,
  field,
});
type Refusal = ReturnType<typeof refusal>;

/**
 * Server giả cho test màn Ca: giữ ca, đơn chờ và các khóa chống trùng, theo quy tắc của api/openapi.yaml. Số đáng có chỉ
 * được trả về từ lần đếm đầu tiên, như server thật.
 */
export class ShiftServer {
  shifts: Shift[] = [];
  /** Tiền mặt đã bán trong ca đang mở. App không được biết số này trước khi đếm. */
  cashSales = 0;
  waiting: Schemas["Order"][] = [];
  writes: Write[] = [];
  /** Các lần đọc, theo đường dẫn kèm tham số. */
  reads: string[] = [];
  private answers = new Map<string, Shift>();
  private failures = new Map<string, () => Response>();
  private lost = new Set<string>();
  private held = new Map<string, Promise<void>>();

  get current(): Shift | undefined {
    return this.shifts.find((s) => s.status !== "CLOSED");
  }

  /** Mọi lần gọi `op` từ giờ trả lời bằng `answer`; null thì chạy bình thường lại. */
  fail(op: string, answer: (() => Response) | null): void {
    if (answer) this.failures.set(op, answer);
    else this.failures.delete(op);
  }

  /** Server ghi xong lần gọi `op` tới rồi mới mất trả lời. */
  loseAnswer(op: string): void {
    this.lost.add(op);
  }

  /** Giữ các lần gọi `op` đến khi gọi hàm trả về. */
  hold(op: string): () => void {
    let release = () => {};
    this.held.set(op, new Promise((resolve) => (release = resolve)));
    return () => {
      this.held.delete(op);
      release();
    };
  }

  of = (op: string): Write[] => this.writes.filter((w) => w.op === op);

  open(opening_cash: number, by = this.me()): Shift | Refusal {
    if (this.current) return refusal(409, "shift_already_open", "Đã có ca chưa chốt, hãy tải lại để xem ca đó");
    const shift: Shift = {
      id: `ca-${this.shifts.length + 1}`,
      status: "OPEN",
      opened_by: by,
      opened_at: new Date().toISOString(),
      opening_cash,
      movements: [],
      counts: [],
    };
    this.shifts.push(shift);
    return shift;
  }

  move(id: string, body: Schemas["CashMovementInput"], by = this.me()): Shift | Refusal {
    const shift = this.find(id);
    if (shift.status !== "OPEN") {
      return refusal(409, "invalid_state", "Ca đang đếm két, không ghi thu chi được nữa");
    }
    const { length } = shift.movements;
    shift.movements.push({ id: `tc-${length + 1}`, ...body, created_by: by, created_at: new Date().toISOString() });
    return shift;
  }

  count(id: string, counted_cash: number, by = this.me()): Shift | Refusal {
    const shift = this.find(id);
    if (shift.status === "CLOSED") return refusal(409, "invalid_state", "Ca này đã chốt");
    if (this.waiting.length > 0) {
      const message = "Còn đơn chờ thanh toán, hãy thu tiền hoặc hủy trước khi đếm két";
      return refusal(409, "shift_has_pending_orders", message);
    }
    shift.status = "COUNTING";
    const { length } = shift.counts;
    shift.counts.push({
      id: `dem-${length + 1}`,
      counted_cash,
      counted_by: by,
      counted_at: new Date().toISOString(),
    });
    const moved = shift.movements.reduce((sum, m) => sum + (m.kind === "in" ? m.amount : -m.amount), 0);
    const expected_cash = shift.opening_cash + this.cashSales + moved;
    shift.result = {
      cash_sales: this.cashSales,
      transfer_demo: 0,
      expected_cash,
      difference: counted_cash - expected_cash,
    };
    return shift;
  }

  close(id: string, { count_id, note }: Schemas["ShiftClose"], by = this.me()): Shift | Refusal {
    const shift = this.find(id);
    if (shift.status === "CLOSED") return refusal(409, "invalid_state", "Ca này đã chốt");
    if (shift.counts.at(-1)?.id !== count_id) {
      return refusal(409, "invalid_state", "Két vừa được đếm lại, hãy xem kết quả mới rồi chốt");
    }
    if (shift.result?.difference !== 0 && !note) {
      return refusal(400, "note_required", "Tiền trong két bị chênh lệch, hãy ghi chú lý do", "note");
    }
    return Object.assign(shift, { status: "CLOSED", closed_by: by, closed_at: new Date().toISOString(), note });
  }

  /** Đưa server này vào MSW. */
  install(): this {
    const write = <B>(path: string, op: string, status: number, work: (body: B, id: string) => Shift | Refusal) =>
      http.post(at(path), async ({ request, params }) => {
        const text = await request.text();
        const key = request.headers.get("Idempotency-Key") ?? "";
        this.writes.push({ op, key, text });
        await this.held.get(op);
        const failed = this.failures.get(op);
        if (failed) return failed();
        const slot = `${FakeHost.current.state.staff?.id} ${key} ${op} ${text}`;
        const result = this.answers.get(slot) ?? work(JSON.parse(text) as B, String(params.id ?? ""));
        if ("code" in result) return failure(result.status, result.code, result.message, result.field);
        // Gửi lại thì nhận đúng câu trả lời của lần đầu, dù ca đã đổi.
        this.answers.set(slot, structuredClone(result));
        if (this.lost.delete(op)) return offline();
        return HttpResponse.json(structuredClone(result), { status });
      });
    const read = (path: string, op: string, reply: (query: URLSearchParams) => object) =>
      http.get(at(path), async ({ request }) => {
        const url = new URL(request.url);
        this.reads.push(url.pathname + url.search);
        const answer = structuredClone(reply(url.searchParams));
        await this.held.get(op);
        return this.failures.get(op)?.() ?? HttpResponse.json(answer);
      });
    handle(
      write<Schemas["ShiftOpen"]>("/v1/shifts", "openShift", 201, (b) => this.open(b.opening_cash)),
      write<Schemas["CashMovementInput"]>("/v1/shifts/:id/movements", "addCashMovement", 200, (b, id) =>
        this.move(id, b),
      ),
      write<Schemas["CashCountInput"]>("/v1/shifts/:id/counts", "countShift", 200, (b, id) =>
        this.count(id, b.counted_cash),
      ),
      write<Schemas["ShiftClose"]>("/v1/shifts/:id/close", "closeShift", 200, (b, id) => this.close(id, b)),
      read("/v1/shifts/current", "getCurrentShift", () => (this.current ? { shift: this.current } : {})),
      read("/v1/shifts", "listShifts", (query) => {
        const from = Number(query.get("cursor") ?? 0);
        const newest = this.shifts.toReversed();
        const more = newest.length > from + 50 ? { next_cursor: String(from + 50) } : {};
        return { shifts: newest.slice(from, from + 50), ...more };
      }),
      read("/v1/orders", "listOrders", () => ({ orders: this.waiting })),
    );
    return this;
  }

  private me(): Schemas["StaffRef"] {
    const { staff } = FakeHost.current.state;
    return { id: staff?.id ?? "", display_name: staff?.display_name ?? "" };
  }

  private find(id: string): Shift {
    const shift = this.shifts.find((s) => s.id === id);
    if (!shift) throw new Error(`không có ca ${id}`);
    return shift;
  }
}
