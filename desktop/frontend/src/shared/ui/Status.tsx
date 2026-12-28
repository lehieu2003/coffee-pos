import type { ReactNode } from "react";
import { type Tone, tones } from "./tones";

/** Nhãn trạng thái trong bảng và form, như "Hết hàng". Thấp và không có viền để không giống nút. */
export function Status({ tone, children }: { tone: Tone; children: ReactNode }) {
  return (
    <span className={`inline-block rounded-control px-8 py-4 text-small font-medium ${tones[tone]}`}>{children}</span>
  );
}
