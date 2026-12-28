import type { Draft } from "../model/draft";
import type { Operation, Pending } from "../model/request";

/** Phần việc dở của một nhân viên với một máy chủ. */
export interface Own {
  /** Việc ghi chưa rõ kết quả, kể cả khi đang gửi. */
  pending: Pending | null;
  draft: Draft | null;
}

/** Việc dở của mọi người dùng máy này, theo `ownerKey`. */
export type People = Record<string, Own>;

export const ownerKey = (server: string, staff: string): string => `${staff}@${server}`;

type Fields = Record<string, unknown>;

const isObject = (value: unknown): value is Fields =>
  typeof value === "object" && value !== null && !Array.isArray(value);
const areTexts = (value: Fields, names: string[]) => names.every((name) => typeof value[name] === "string");

const operations: Operation[] = ["openShift", "addCashMovement", "countShift", "closeShift"];

const isPending = (value: unknown): boolean =>
  isObject(value) &&
  areTexts(value, ["key", "body", "at"]) &&
  operations.some((operation) => operation === value.operation) &&
  (value.shift_id === null || typeof value.shift_id === "string");

const isDraft = (value: unknown): boolean =>
  isObject(value) &&
  areTexts(value, ["shift_id", "total", "note"]) &&
  typeof value.counting === "boolean" &&
  (value.by === "notes" || value.by === "total") &&
  isObject(value.notes) &&
  areTexts(value.notes, Object.keys(value.notes));

const isOwn = (value: unknown): boolean =>
  isObject(value) &&
  (value.pending === null || isPending(value.pending)) &&
  (value.draft === null || isDraft(value.draft));

/** Đọc nội dung file, hoặc null khi file hỏng hay do bản app khác ghi. */
export function parsePeople(content: string): People | null {
  try {
    const value: unknown = JSON.parse(content);
    const fine = isObject(value) && value.version === 1 && isObject(value.people);
    return fine && Object.values(value.people as Fields).every(isOwn) ? (value.people as People) : null;
  } catch {
    return null;
  }
}

export const writePeople = (people: People): string => JSON.stringify({ version: 1, people });
