import { type Shift, sumOf } from "../model/shift";
import { AmountRow } from "./AmountRow";
import { Difference } from "./Difference";

/**
 * Cách tính số đáng có và chênh lệch. Không có `result` thì chỉ hiện tiền đầu ca: tổng nào khác cũng là gợi ý về số đáng có
 * cho người chưa đếm.
 */
export function Breakdown({ shift }: { shift: Shift }) {
  const { opening_cash, result, counts } = shift;
  const last = counts.at(-1);
  if (!result || !last) {
    return (
      <dl>
        <AmountRow name="Tiền đầu ca" amount={opening_cash} />
      </dl>
    );
  }
  return (
    <div role="group" aria-label="Kết quả đếm két" className="flex flex-col gap-12">
      <Difference value={result.difference} />
      <dl>
        <AmountRow name="Tiền đầu ca" amount={opening_cash} />
        <AmountRow name="Tiền mặt đã thu" amount={result.cash_sales} />
        <AmountRow name="Thu khác" amount={sumOf(shift, "in")} />
        <AmountRow name="Chi khác" amount={-sumOf(shift, "out")} />
      </dl>
      <dl className="border-t border-line pt-8">
        <AmountRow name="Đáng có trong két" amount={result.expected_cash} strong />
        <AmountRow name="Đếm được lần cuối" amount={last.counted_cash} strong />
      </dl>
      {result.transfer_demo > 0 && (
        <dl className="text-muted">
          <AmountRow name="Chuyển khoản demo, không tính vào két" amount={result.transfer_demo} />
        </dl>
      )}
    </div>
  );
}
