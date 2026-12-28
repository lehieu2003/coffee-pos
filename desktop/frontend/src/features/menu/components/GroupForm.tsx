import { useState } from "react";
import { Checkbox } from "@/shared/ui/Checkbox";
import { Input } from "@/shared/ui/Field";
import { api, ok } from "@/platform/api";
import { checkCount, checkName, parseCount } from "../model/checks";
import { EditorFrame, Section } from "./EditorFrame";
import { type Group, putGroup } from "../model/menu";
import { checkRows, editRows, explainDuplicate, newRow, options, rowField, rowsBody, rowsContent } from "../model/rows";
import { RowsEditor } from "./RowsEditor";
import { type EditorProps, useEditor } from "./useEditor";

const maxSelect = 50;

/** Số tùy chọn ít nhất khách phải chọn. */
function checkLeast(least: string, most: string): string {
  const [low, high] = [parseCount(least, maxSelect), parseCount(most, maxSelect)];
  if (low !== null && high !== null && low > high) return "Không được lớn hơn số nhiều nhất";
  return checkCount(least, maxSelect);
}

/** Form thêm hoặc sửa nhóm tùy chọn. */
export function GroupForm(props: EditorProps<Group>) {
  const { item, data, onLeave } = props;
  const [name, setName] = useState(item?.name ?? "");
  const [least, setLeast] = useState(String(item?.min_select ?? 0));
  const [most, setMost] = useState(String(item?.max_select ?? 1));
  const [active, setActive] = useState(item?.active ?? true);
  const [rows, setRows] = useState(() => (item ? editRows(item.modifiers, data.stock.isSoldOut) : [newRow(options)]));

  const editor = useEditor<Group>({
    ...props,
    noun: "nhóm",
    name,
    content: [name.trim(), least.trim(), most.trim(), active, rowsContent(rows)],
    checks: () => [
      ["name", checkName(name, "Nhập tên nhóm")],
      ["min_select", checkLeast(least, most)],
      ["max_select", checkCount(most, maxSelect)],
      ...checkRows(rows, options),
      [options.path, ""],
    ],
    send: () => {
      const body = {
        name: name.trim(),
        min_select: parseCount(least, maxSelect) ?? 0,
        max_select: parseCount(most, maxSelect) ?? 0,
        active,
        modifiers: rowsBody(rows),
      };
      if (!item) return ok(api.POST("/v1/modifier-groups", { body }));
      const { id, version } = item;
      return ok(api.PUT("/v1/modifier-groups/{id}", { params: { path: { id } }, body: { ...body, version } }));
    },
    put: putGroup,
    find: ({ modifier_groups }) => modifier_groups,
    // Thêm lại một tùy chọn cũ thì server dùng lại dòng cũ, có thể vẫn đang hết hàng.
    note: ({ modifiers }) => {
      const before = new Set(item?.modifiers.filter((x) => x.active).map((x) => x.id));
      const out = modifiers.filter((x) => x.active && x.sold_out && !before.has(x.id));
      return out.length > 0 ? `Đang hết hàng: ${out.map((x) => x.name).join(", ")}` : "";
    },
    fieldOf: (path) => rowField(path, rows),
    duplicate: (field) => explainDuplicate(field, rows, options),
  });
  const { form, busy } = editor;

  return (
    <EditorFrame editor={editor} onLeave={onLeave}>
      <Input
        label="Tên nhóm"
        // oxlint-disable-next-line jsx-a11y/no-autofocus -- Form mở từ một nút, nên focus vào ô đầu tiên.
        autoFocus
        {...form.input("name", name, setName, (text) => checkName(text, ""))}
      />
      <div className="flex items-start gap-12">
        <Input
          label="Chọn ít nhất"
          numeric
          inputMode="numeric"
          {...form.input("min_select", least, setLeast, (text) => checkLeast(text, most))}
        />
        <Input
          label="Chọn nhiều nhất"
          numeric
          inputMode="numeric"
          {...form.input("max_select", most, setMost, (text) => checkCount(text, maxSelect))}
        />
      </div>
      <Checkbox label="Đang dùng" checked={active} onChange={setActive} disabled={busy} />
      <Section title="Tùy chọn và giá thêm">
        <RowsEditor kind={options} rows={rows} onChange={setRows} form={form} busy={busy} />
      </Section>
    </EditorFrame>
  );
}
