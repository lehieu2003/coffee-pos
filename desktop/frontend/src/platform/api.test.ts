import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, test } from "vitest";
import { FakeHost, staff } from "@/test/host";
import { at, failure, handle, offline } from "@/test/server";
import { api, ok } from "./api";
import { ApiError, isForbidden, isUnclear } from "./errors";
import { getSession, startSession } from "./session";

const lan = staff("lan", ["menu.read", "menu.manage"]);
let host: FakeHost;

beforeEach(async () => {
  host = FakeHost.current;
  host.accounts = [lan, staff("hoa")];
  host.signIn(lan);
  await startSession();
});

/** Ghi lại mọi yêu cầu tạo danh mục và trả lời bằng `reply`. */
function categories(reply: (n: number) => Response | Promise<Response>) {
  const seen: { body: string; key: string | null }[] = [];
  handle(
    http.post(at("/v1/categories"), async ({ request }) => {
      seen.push({ body: await request.text(), key: request.headers.get("Idempotency-Key") });
      return reply(seen.length);
    }),
  );
  return seen;
}

const created = () =>
  HttpResponse.json({ id: "c1", name: "Cà phê", position: 0, active: true, version: 1 }, { status: 201 });
const create = (body = { name: "Cà phê", position: 0, active: true }, signal?: AbortSignal) =>
  ok(api.POST("/v1/categories", { body, headers: { "Idempotency-Key": "k-1" }, signal }));

const settled = async (promise: Promise<unknown>) => {
  let done = false;
  void promise.then(
    () => (done = true),
    () => (done = true),
  );
  await new Promise((resolve) => setTimeout(resolve, 30));
  return done;
};

test("trả dữ liệu, giữ nguyên thân và Idempotency-Key", async () => {
  const seen = categories(created);
  await expect(create()).resolves.toMatchObject({ id: "c1" });
  expect(seen).toEqual([{ body: '{"name":"Cà phê","position":0,"active":true}', key: "k-1" }]);
});

test("lỗi của server thành ApiError", async () => {
  categories(() => failure(409, "duplicate_name", "Tên đã có", "name"));
  const err = await create().catch((e: unknown) => e);
  expect(err).toBeInstanceOf(ApiError);
  expect(err).toMatchObject({ code: "duplicate_name", message: "Tên đã có", field: "name", status: 409 });
});

test.each([
  ["mất mạng", offline, true],
  ["lỗi giữa chừng", () => failure(500, "internal"), true],
  ["proxy 502", () => failure(502, "unavailable"), true],
  ["proxy 504", () => failure(504, "forbidden"), true],
  ["từ chối", () => failure(409, "version_conflict"), false],
  // Mất kết nối đến cơ sở dữ liệu ngay sau COMMIT cũng thành 503.
  ["503", () => failure(503, "unavailable"), true],
  ["fetch hỏng", () => HttpResponse.error(), true],
])("isUnclear khi %s, và không tự gửi lại", async (_, reply, want) => {
  const seen = categories(reply);
  const err = await create().catch((e: unknown) => e);
  expect(isUnclear(err)).toBe(want);
  expect(seen).toHaveLength(1);
});

test("isUnclear và isForbidden với lỗi lạ", () => {
  expect(isUnclear(new Error("x"))).toBe(false);
  expect(isForbidden(undefined)).toBe(false);
});

describe("hết phiên", () => {
  test("chờ đăng nhập lại rồi gửi lại một lần với đúng nội dung", async () => {
    const seen = categories(created);
    const body = { name: "Trà", position: 1, active: true };
    host.expire();
    const result = create(body);
    body.name = "đã sửa sau khi gửi";
    expect(await settled(result)).toBe(false);
    expect(seen).toHaveLength(0);
    host.signIn(lan);
    await expect(result).resolves.toMatchObject({ id: "c1" });
    expect(seen).toEqual([{ body: '{"name":"Trà","position":1,"active":true}', key: "k-1" }]);
  });

  test("401 khi phiên đã được mở lại thì gửi lại ngay", async () => {
    const seen = categories((n) => (n === 1 ? failure(401, "unauthenticated") : created()));
    await create();
    expect(seen).toHaveLength(2);
  });

  test("401 đến trước sự kiện hết phiên: hỏi lại trạng thái, không gửi dồn", async () => {
    let requests = 0;
    handle(
      http.get(at("/v1/menu"), () => {
        requests++;
        return HttpResponse.json({});
      }),
    );
    host.live = false;
    host.state = { ...host.state, needs_login: true, seq: host.state.seq + 1 }; // Chưa phát sự kiện.
    const result = ok(api.GET("/v1/menu"));
    expect(await settled(result)).toBe(false);
    expect(getSession().needs_login).toBe(true);
    expect(requests).toBe(0);
    host.signIn(lan);
    await result;
    expect(requests).toBe(1);
  });

  test("kết quả của yêu cầu khác được giữ đến khi đăng nhập lại", async () => {
    let answer = () => {};
    const waiting = new Promise<void>((resolve) => (answer = resolve));
    const seen = categories(async () => {
      await waiting;
      return failure(409, "version_conflict");
    });
    const result = create();
    await expect.poll(() => seen.length).toBe(1);
    host.expire();
    answer();
    expect(await settled(result)).toBe(false);
    host.signIn(lan);
    await expect(result).rejects.toMatchObject({ code: "version_conflict" });
    expect(seen).toHaveLength(1);
  });

  test.each([
    ["người khác đăng nhập", () => host.signIn(staff("hoa"))],
    ["đăng xuất", () => host.set({ staff: null, needs_login: false, visit: host.state.visit + 1 })],
  ])("%s thì việc cũ bị bỏ", async (_, leave) => {
    const seen = categories(created);
    host.expire();
    const result = create();
    await settled(result);
    leave();
    expect(await settled(result)).toBe(false);
    expect(seen).toHaveLength(0);
  });

  test("màn đóng trong lúc chờ thì thôi chờ", async () => {
    const seen = categories(created);
    host.expire();
    const screen = new AbortController();
    const result = create(undefined, screen.signal);
    await settled(result);
    screen.abort();
    await expect(result).rejects.toMatchObject({ name: "AbortError" });
    host.signIn(lan);
    await settled(Promise.resolve());
    expect(seen).toHaveLength(0);
  });
});

describe("không có quyền", () => {
  test("đọc lại quyền, và báo việc ghi bị từ chối khi quyền đã đổi", async () => {
    categories(() => failure(403, "forbidden"));
    host.accounts = [staff("lan", ["menu.read"])];
    const err = await create().catch((e: unknown) => e);
    expect(isForbidden(err)).toBe(true);
    expect(getSession()).toMatchObject({ staff: { permissions: ["menu.read"] }, refused: true });
  });

  test("quyền không đổi thì màn hình tự báo", async () => {
    categories(() => failure(403, "forbidden"));
    await create().catch(() => {});
    expect(host.calls).toContain("Session.Refresh");
    expect(getSession().refused).toBe(false);
  });

  test("việc đọc bị từ chối thì chỉ đọc lại quyền", async () => {
    handle(http.get(at("/v1/staff"), () => failure(403, "forbidden")));
    host.accounts = [staff("lan", [])];
    await ok(api.GET("/v1/staff")).catch(() => {});
    expect(getSession()).toMatchObject({ staff: { permissions: [] }, refused: false });
  });
});
