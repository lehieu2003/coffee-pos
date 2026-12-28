import { http, HttpResponse, type JsonBodyType } from "msw";
import { setupServer } from "msw/node";
import type { ErrorCode } from "@/platform/errors";
import { FakeHost } from "./host";

/** Địa chỉ bridge mà trang gọi trên Windows; test dùng nó vì fetch của Node không nhận scheme riêng. */
const base = "http://pos.localhost";

/** Đường dẫn của một operation, để dùng với `http.get(at("/v1/menu"), ...)`. */
export const at = (path: string): string => base + path;

/** Phản hồi lỗi theo hợp đồng API. */
export function failure(status: number, code: ErrorCode, message = `Lỗi ${code}`, field?: string) {
  return HttpResponse.json<JsonBodyType>({ code, message, field, request_id: "r1" }, { status });
}

/** Mất mạng, theo cách bridge báo. */
export const offline = () => failure(504, "offline", "Không kết nối được máy chủ. Hãy kiểm tra mạng rồi thử lại.");

/** Kiểm tra lượt dùng và phiên như bridge thật, rồi để handler của test trả lời. */
const bridge = http.all(at("/v1/*"), ({ request }) => {
  const { state, live } = FakeHost.current;
  if (request.headers.get("X-Pos-Visit") !== String(state.visit)) return failure(409, "session_changed");
  if (!live) return failure(401, "unauthenticated");
  return undefined;
});

export const server = setupServer(bridge);

/** Thêm handler cho test đang chạy; phiên vẫn được kiểm tra trước. */
export function handle(...handlers: Parameters<typeof server.use>): void {
  server.use(bridge, ...handlers);
}
