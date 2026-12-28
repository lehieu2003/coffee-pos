import type { HttpResponse } from "msw";
import type { Schemas } from "@/platform/api";
import type { ErrorCode } from "@/platform/errors";
import { failure } from "./server";

export type Answer = HttpResponse<Schemas["Error"]>;

/** Lỗi mà một operation trả thay cho kết quả. */
export const refuse = (status: number, code: ErrorCode, message: string, field?: string): Answer =>
  failure(status, code, message, field) as Answer;

/** Dạng để so tên trùng. */
export const key = (name: string): string => name.normalize("NFC").trim().toLowerCase();

/** Thay phần tử cùng ID hoặc thêm vào cuối. */
export function put<T extends { id: string }>(list: T[], value: T): T {
  const i = list.findIndex((x) => x.id === value.id);
  if (i < 0) list.push(value);
  else list[i] = value;
  return value;
}
