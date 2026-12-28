import { runtime } from "mygo-runtime";
import createClient from "openapi-fetch";
import type { components, paths } from "@/generated/api";
import { ApiError } from "./errors";
import { getSession, refreshSession, setRefused, subscribeSession, syncSession } from "./session";

export type Schemas = components["schemas"];
export type Permission = Schemas["Permission"];

// WebView2 phục vụ scheme riêng dưới dạng http://<scheme>.localhost.
const origin = () => (runtime().platform === "win32" ? "http://pos.localhost" : "pos://localhost");

/**
 * Chờ đến khi phiên của lượt `visit` dùng được. Người khác đăng nhập hoặc đăng xuất thì lượt đó đã hết: việc của người
 * trước bị bỏ, và chỉ còn chờ màn hình hủy nó.
 */
function ready(visit: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const finish = (settle: () => void) => {
      unsubscribe();
      signal.removeEventListener("abort", check);
      settle();
    };
    const check = () => {
      const session = getSession();
      if (signal.aborted) finish(() => reject(signal.reason));
      else if (session.visit !== visit) unsubscribe();
      else if (!session.needs_login) finish(resolve);
    };
    const unsubscribe = subscribeSession(check);
    signal.addEventListener("abort", check);
    check();
  });
}

interface Answer {
  response: Response;
  content: ArrayBuffer;
}

const codeOf = ({ content }: Answer): unknown => {
  try {
    return (JSON.parse(new TextDecoder().decode(content)) as { code?: unknown } | null)?.code;
  } catch {
    return undefined;
  }
};

/**
 * Gửi một yêu cầu qua phần Go. Hết phiên thì yêu cầu bị 401 chờ đăng nhập lại rồi được gửi lại với đúng nội dung cũ, một
 * lần cho mỗi lần đăng nhập. Hết giờ và đứt mạng không tự gửi lại, vì server có thể đã ghi. Trong lúc hết phiên, mọi kết
 * quả được giữ lại để không có gì hiện đè lên hộp đăng nhập lại.
 */
async function send(request: Request): Promise<Response> {
  const { visit, staff } = getSession();
  const { method, signal } = request;
  const url = new URL(request.url);
  const target = origin() + url.pathname + url.search;
  const headers = new Headers(request.headers);
  headers.set("X-Pos-Visit", String(visit));
  const body = method === "GET" ? undefined : await request.arrayBuffer();

  const attempt = async (): Promise<Answer> => {
    const response = await fetch(target, { method, headers, body: body?.byteLength ? body : undefined, signal });
    return { response, content: await response.arrayBuffer() };
  };

  for (;;) {
    await ready(visit, signal);
    let answer: Answer;
    try {
      answer = await attempt();
    } catch {
      await ready(visit, signal);
      throw new ApiError("offline", "Không kết nối được máy chủ. Hãy kiểm tra mạng rồi thử lại.", 0);
    }
    const code = answer.response.ok ? undefined : codeOf(answer);
    if (code === "unauthenticated" || code === "session_changed") {
      await syncSession();
      if (code === "unauthenticated") continue;
    }
    if (code === "forbidden") {
      await refreshSession();
      const now = getSession();
      const changed = String(now.staff?.permissions) !== String(staff?.permissions);
      // Màn đang mở có thể vừa đóng vì mất quyền, nên lời báo việc ghi không thành phải nằm ngoài màn.
      if (changed && method !== "GET" && now.visit === visit) setRefused(true);
    }
    await ready(visit, signal);
    const { status } = answer.response;
    return new Response(status === 204 ? null : answer.content, { status, headers: answer.response.headers });
  }
}

/**
 * Client của API. Kiểu sinh từ `api/openapi.yaml`. Bọc lời gọi bằng `ok` để nhận thẳng dữ liệu:
 *
 *     const menu = await ok(api.GET("/v1/menu", { signal }));
 */
export const api = createClient<paths>({ baseUrl: "http://pos.localhost", fetch: send });

interface Outcome {
  data?: unknown;
  error?: unknown;
  response: Response;
}

type Data<R> = R extends { error?: never; data: infer D } ? D : never;

/** Trả về dữ liệu của một lời gọi `api`, hoặc ném `ApiError`. */
export async function ok<R extends Outcome>(call: Promise<R>): Promise<Data<R>> {
  const { data, error, response } = await call;
  if (response.ok) return data as Data<R>;
  const { code, message, field } = (error ?? {}) as Partial<Schemas["Error"]>;
  if (!code || !message) {
    throw new ApiError("internal", "Máy chủ đang gặp sự cố. Hãy thử lại sau ít phút.", response.status);
  }
  throw new ApiError(code, message, response.status, field);
}
