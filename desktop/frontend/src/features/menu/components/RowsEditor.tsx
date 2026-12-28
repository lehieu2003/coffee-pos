import { PlusIcon } from "@phosphor-icons/react/dist/csr/Plus";
import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { Secondary } from "@/shared/ui/Button";
import { Notice, Status } from "@/shared/ui/Feedback";
import { Input } from "@/shared/ui/Field";
import type { Form } from "@/shared/hooks/useForm";
import { parseMoney } from "@/shared/format/money";
import { checkName, checkPrice, priceText } from "../model/checks";
import { Mover, moved } from "./Mover";
import { newRow, type Row, type RowKind } from "../model/rows";

interface RowsEditorProps {
  kind: RowKind;
  rows: Row[];
  onChange: (rows: Row[]) => void;
  form: Form;
  busy: boolean;
}

/** Danh sách size hoặc tùy chọn: sửa tên và giá, chuyển chỗ, bỏ và thêm. */
export function RowsEditor({ kind, rows, onChange, form, busy }: RowsEditorProps) {
  const { noun, path, priceLabel, limit } = kind;
  const failure = form.error(path);
  const change = (key: string, part: "name" | "price", value: string) => {
    onChange(rows.map((row) => (row.key === key ? { ...row, [part]: value } : row)));
  };
  const replace = (next: Row[]) => {
    onChange(next);
    if (next.length !== rows.length) form.setError(path, "");
  };
  /** Giá đúng được viết lại cho dễ đọc. Giá sai thì giữ nguyên chữ đã gõ. */
  const rewrite = ({ key, price }: Row) => {
    const parsed = parseMoney(price);
    if (parsed.ok && checkPrice(price) === "") change(key, "price", priceText(parsed.value));
  };
  return (
    <>
      {rows.map((row, index) => {
        const { key } = row;
        const name = `${noun} ${index + 1}`;
        const price = form.input(`${key}.price`, row.price, (value) => change(key, "price", value), checkPrice);
        return (
          <div key={key} role="group" aria-label={name} className="flex w-full flex-col gap-8">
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
                count={rows.length}
                busy={busy}
                onMove={(to) => replace(moved(rows, index, to))}
                onRemove={() => {
                  replace(rows.filter((other) => other !== row));
                  form.focus(path);
                }}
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
                    (value) => change(key, "name", value),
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
                    rewrite(row);
                  }}
                />
              </div>
            </div>
          </div>
        );
      })}
      {failure && (
        <Notice tone="danger" icon={WarningCircleIcon} alert>
          {failure}
        </Notice>
      )}
      <Secondary
        label={`Thêm ${noun}`}
        icon={PlusIcon}
        disabled={busy || rows.length >= limit}
        onClick={() => {
          const row = newRow(kind);
          replace([...rows, row]);
          form.focus(`${row.key}.name`);
        }}
        ref={form.control(path)}
      />
    </>
  );
}
