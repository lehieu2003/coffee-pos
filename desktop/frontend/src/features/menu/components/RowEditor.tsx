import { parseMoney } from "@/shared/format/money";
import type { Form } from "@/shared/hooks/useForm";
import { Input } from "@/shared/ui/Input";
import { Status } from "@/shared/ui/Status";
import { checkName, checkPrice, priceText } from "../model/checks";
import type { Row, RowKind } from "../model/rows";
import { Mover } from "./Mover";

interface RowEditorProps {
  kind: RowKind;
  row: Row;
  index: number;
  count: number;
  onChange: (part: "name" | "price", value: string) => void;
  onMove: (to: number) => void;
  onRemove: () => void;
  form: Form;
  busy: boolean;
}

/** Một size hoặc tùy chọn: tên, giá, và các nút chuyển chỗ, bỏ. */
export function RowEditor({ kind, row, index, count, onChange, onMove, onRemove, form, busy }: RowEditorProps) {
  const { noun, priceLabel } = kind;
  const { key } = row;
  const name = `${noun} ${index + 1}`;
  const price = form.input(`${key}.price`, row.price, (value) => onChange("price", value), checkPrice);
  /** Giá đúng được viết lại cho dễ đọc. Giá sai thì giữ nguyên chữ đã gõ. */
  const rewrite = () => {
    const parsed = parseMoney(row.price);
    if (parsed.ok && checkPrice(row.price) === "") onChange("price", priceText(parsed.value));
  };
  return (
    <div role="group" aria-label={name} className="flex w-full flex-col gap-8">
      <div className="flex items-center gap-8">
        <div className="flex min-w-0 grow flex-wrap items-center gap-8">
          <span className="font-semibold first-letter:uppercase">{name}</span>
          {row.soldOut && <Status tone="warning">Hết hàng</Status>}
        </div>
        <Mover
          form={form}
          field={key}
          name={name}
          index={index}
          count={count}
          busy={busy}
          onMove={onMove}
          onRemove={onRemove}
        />
      </div>
      <div className="flex items-start gap-12">
        <div className="min-w-0 grow basis-0">
          <Input
            label="Tên"
            aria-label={`Tên ${name}`}
            {...form.input(
              `${key}.name`,
              row.name,
              (value) => onChange("name", value),
              (text) => checkName(text, ""),
            )}
          />
        </div>
        <div className="w-column shrink-0">
          <Input
            label={priceLabel}
            aria-label={`${priceLabel} ${name}`}
            numeric
            {...price}
            onBlur={() => {
              price.onBlur();
              rewrite();
            }}
          />
        </div>
      </div>
    </div>
  );
}
