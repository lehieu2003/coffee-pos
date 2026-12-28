import { formatMoney } from "@/shared/format/money";

/** Một dòng tên và số tiền trong `dl`. */
export function AmountRow({ name, amount, strong }: { name: string; amount: number; strong?: boolean }) {
  return (
    <div className={`flex items-baseline justify-between gap-12 py-4 ${strong ? "font-semibold" : ""}`}>
      <dt className="min-w-0 wrap-break-word">{name}</dt>
      <dd className="digits shrink-0 text-right">{formatMoney(amount)}</dd>
    </div>
  );
}
