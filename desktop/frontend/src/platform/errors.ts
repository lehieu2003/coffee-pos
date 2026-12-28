import type { components } from "@/generated/api";

/** Mã lỗi của hợp đồng API, và hai mã do phần Go tạo: không có câu trả lời, và người dùng đã đổi. */
export type ErrorCode = components["schemas"]["ErrorCode"] | "offline" | "session_changed";

/** Lỗi của một yêu cầu. `message` là tiếng Việt, hiện được cho người dùng. */
export class ApiError extends Error {
  override readonly name = "ApiError";

  constructor(
    readonly code: ErrorCode,
    message: string,
    readonly status: number,
    /** Trường sai trong nội dung gửi đi, như `variants[0].price`. */
    readonly field?: string,
  ) {
    super(message);
  }
}

/**
 * Cho biết server có thể đã làm việc này dù báo lỗi: mất trả lời, hết giờ, hoặc lỗi giữa chừng. Khi đó màn hình nói
 * "chưa rõ" và đọc lại từ server, không nói là thất bại. 503 cũng vậy: server có thể mất cơ sở dữ liệu ngay sau COMMIT.
 */
export function isUnclear(err: unknown): boolean {
  if (!(err instanceof ApiError)) return false;
  return err.code === "offline" || err.code === "internal" || [502, 503, 504].includes(err.status);
}

/** Người dùng không có quyền. `Shell` tự đóng màn không còn được dùng, nên màn hình không hẹn tải lại. */
export function isForbidden(err: unknown): boolean {
  return err instanceof ApiError && err.code === "forbidden";
}
