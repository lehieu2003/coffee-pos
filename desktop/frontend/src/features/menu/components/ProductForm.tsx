import { EyeSlashIcon } from "@phosphor-icons/react/dist/csr/EyeSlash";
import { useState } from "react";
import { Checkbox } from "@/shared/ui/Checkbox";
import { Notice } from "@/shared/ui/Feedback";
import { Input, TextArea } from "@/shared/ui/Field";
import { Select } from "@/shared/ui/Select";
import { api, ok } from "@/platform/api";
import { checkDescription, checkName } from "../model/checks";
import { EditorFrame, Section } from "./EditorFrame";
import { GroupLinks } from "./GroupLinks";
import { marked, type Product, putProduct } from "../model/menu";
import { checkRows, editRows, explainDuplicate, newRow, rowField, rowsBody, rowsContent, sizes } from "../model/rows";
import { RowsEditor } from "./RowsEditor";
import { type EditorProps, useEditor } from "./useEditor";

interface ProductFormProps extends EditorProps<Product> {
  /** Danh mục chọn sẵn khi thêm món. */
  category: string | null;
  onSaved: (saved: Product) => void;
}

/** Form thêm hoặc sửa món. */
export function ProductForm({ category: preset, ...props }: ProductFormProps) {
  const { item, menu, onLeave } = props;
  const [name, setName] = useState(item?.name ?? "");
  const [category, setCategory] = useState(item?.category_id ?? preset);
  const [description, setDescription] = useState(item?.description ?? "");
  const [active, setActive] = useState(item?.active ?? true);
  const [rows, setRows] = useState(() => (item ? editRows(item.variants) : [newRow(sizes)]));
  const [groups, setGroups] = useState(item?.modifier_group_ids ?? []);
  // Món mới xếp cùng lượt với các món cuối, nên quán chưa đặt thứ tự thì món vẫn theo tên.
  const [position] = useState(() => item?.position ?? Math.max(0, ...menu.products.map((p) => p.position)));

  const editor = useEditor<Product>({
    ...props,
    noun: "món",
    name,
    content: [name.trim(), category, description.trim(), active, groups, rowsContent(rows)],
    checks: () => [
      ["name", checkName(name, "Nhập tên món")],
      ["category_id", category === null ? "Chọn một danh mục" : ""],
      ["description", checkDescription(description)],
      ...checkRows(rows, sizes),
      [sizes.path, rows.length === 0 ? "Món cần ít nhất một size" : ""],
    ],
    send: () => {
      const body = {
        name: name.trim(),
        category_id: category ?? "",
        description: description.trim(),
        position,
        active,
        modifier_group_ids: groups,
        variants: rowsBody(rows),
      };
      if (!item) return ok(api.POST("/v1/products", { body }));
      const { id, version } = item;
      return ok(api.PUT("/v1/products/{id}", { params: { path: { id } }, body: { ...body, version } }));
    },
    put: putProduct,
    find: ({ products }) => products,
    fieldOf: (path) => rowField(path, rows),
    duplicate: (field) => explainDuplicate(field, rows, sizes),
  });
  const { form, busy } = editor;
  const chosen = menu.categories.find((c) => c.id === category);

  return (
    <EditorFrame editor={editor} onLeave={onLeave}>
      <Input
        label="Tên món"
        // Sửa thì focus ở lại danh sách, để mũi tên mở món kế.
        // oxlint-disable-next-line jsx-a11y/no-autofocus
        autoFocus={!item}
        {...form.input("name", name, setName, (text) => checkName(text, ""))}
      />
      <Select
        label="Danh mục"
        placeholder="Chọn danh mục"
        value={category}
        onChange={(value) => {
          setCategory(value);
          form.setError("category_id", "");
        }}
        options={menu.categories.map((c) => c.id)}
        name={(id) => marked(menu.categories.find((c) => c.id === id) ?? { name: "", active: true }, "ngừng bán")}
        error={form.error("category_id")}
        disabled={busy}
        ref={form.control("category_id")}
      />
      {active && chosen && !chosen.active && (
        <Notice tone="warning" icon={EyeSlashIcon}>
          Danh mục ngừng bán nên món này đang bị ẩn
        </Notice>
      )}
      <TextArea label="Mô tả" {...form.input("description", description, setDescription, checkDescription)} />
      <Checkbox label="Đang bán" checked={active} onChange={setActive} disabled={busy} />
      <Section title="Size và giá">
        <RowsEditor kind={sizes} rows={rows} onChange={setRows} form={form} busy={busy} />
      </Section>
      <Section title="Nhóm tùy chọn">
        <GroupLinks groups={menu.modifier_groups} chosen={groups} onChange={setGroups} form={form} busy={busy} />
      </Section>
    </EditorFrame>
  );
}
