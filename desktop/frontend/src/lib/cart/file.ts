import type { CartFile, CartLine, HeldCart, OwnCart, Pending } from "./data";

type Shape<T> = { [K in keyof T]-?: (value: unknown) => boolean };

const text = (value: unknown) => typeof value === "string";
const time = (value: unknown) => typeof value === "string" && !Number.isNaN(Date.parse(value));
const optional = (check: (value: unknown) => boolean) => (value: unknown) => value === null || check(value);
const list = (check: (value: unknown) => boolean) => (value: unknown) => Array.isArray(value) && value.every(check);
const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null && !Array.isArray(value);
const object =
  <T>(shape: Shape<T>) =>
  (value: unknown): value is T =>
    isObject(value) && Object.entries<(value: unknown) => boolean>(shape).every(([key, check]) => check(value[key]));

const line = object<CartLine>({
  id: text,
  product_id: text,
  product_name: text,
  variant_id: text,
  variant_name: text,
  modifiers: list(object<CartLine["modifiers"][number]>({ id: text, name: text })),
  quantity: (value) => isQuantity(value),
  note: text,
});

const pending = object<Pending>({
  key: text,
  operation: (value) => ["createOrder", "payOrder", "cancelOrder"].includes(String(value)),
  order_id: optional(text),
  body: text,
  at: time,
});

const cart = object<OwnCart>({
  lines: list(line),
  note: text,
  order: optional(object<NonNullable<OwnCart["order"]>>({ id: text, number: text })),
  pending: optional(pending),
});

const file = object<CartFile>({
  version: (value) => value === 1,
  carts: (value) => isObject(value) && Object.values(value).every(cart),
  held: list(object<HeldCart>({ id: text, at: time, note: text, lines: list(line) })),
});

export function isQuantity(value: unknown): value is number {
  return Number.isInteger(value) && Number(value) >= 1 && Number(value) <= 99;
}

/** Đọc nội dung file, hoặc null khi file hỏng hay do bản app khác ghi. */
export function parseFile(content: string): CartFile | null {
  try {
    const value: unknown = JSON.parse(content);
    return file(value) ? value : null;
  } catch {
    return null;
  }
}

/**
 * Tên file của một máy chủ, vì `Files` chỉ nhận tên ngắn không có `/`. Băm FNV-1a 64 bit: chỉ để hai máy chủ không trùng
 * tên, không phải để giữ bí mật.
 */
export function fileName(server: string): string {
  let hash = 0xcbf29ce484222325n;
  for (const byte of new TextEncoder().encode(server)) {
    hash = BigInt.asUintN(64, (hash ^ BigInt(byte)) * 0x100000001b3n);
  }
  return `cart-${hash.toString(16).padStart(16, "0")}`;
}
