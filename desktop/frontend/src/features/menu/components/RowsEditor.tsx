import { PlusIcon } from "@phosphor-icons/react/dist/csr/Plus";
import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { Secondary } from "@/shared/ui/Button";
import { Notice } from "@/shared/ui/Notice";
import type { Form } from "@/shared/hooks/useForm";
import { RowEditor } from "./RowEditor";
import { moved } from "../model/moved";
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
  const { noun, path, limit } = kind;
  const failure = form.error(path);
  const change = (key: string, part: "name" | "price", value: string) => {
    onChange(rows.map((row) => (row.key === key ? { ...row, [part]: value } : row)));
  };
  const replace = (next: Row[]) => {
    onChange(next);
    if (next.length !== rows.length) form.setError(path, "");
  };
  return (
    <>
      {rows.map((row, index) => (
        <RowEditor
          key={row.key}
          kind={kind}
          row={row}
          index={index}
          count={rows.length}
          onChange={(part, value) => change(row.key, part, value)}
          onMove={(to) => replace(moved(rows, index, to))}
          onRemove={() => {
            replace(rows.filter((other) => other !== row));
            form.focus(path);
          }}
          form={form}
          busy={busy}
        />
      ))}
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
