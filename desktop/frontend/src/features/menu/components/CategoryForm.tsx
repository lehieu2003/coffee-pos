import { EyeSlashIcon } from "@phosphor-icons/react/dist/csr/EyeSlash";
import { useState } from "react";
import { Checkbox } from "@/shared/ui/Checkbox";
import { Notice } from "@/shared/ui/Feedback";
import { Input } from "@/shared/ui/Field";
import { api, ok } from "@/platform/api";
import { checkCount, checkName, parseCount } from "../model/checks";
import { EditorFrame } from "./EditorFrame";
import { type Category, type Menu, putCategory } from "../model/menu";
import { type EditorProps, useEditor } from "./useEditor";

const maxPosition = 10_000;

/** Danh mục mới đứng sau danh mục cuối. */
const nextPosition = ({ categories }: Menu) =>
  Math.min(maxPosition, Math.max(0, ...categories.map((c) => c.position + 1)));

/** Form thêm hoặc sửa danh mục. */
export function CategoryForm(props: EditorProps<Category>) {
  const { item, menu, onLeave } = props;
  const [name, setName] = useState(item?.name ?? "");
  const [position, setPosition] = useState(() => String(item?.position ?? nextPosition(menu)));
  const [active, setActive] = useState(item?.active ?? true);

  const editor = useEditor<Category>({
    ...props,
    noun: "danh mục",
    name,
    content: [name.trim(), position.trim(), active],
    checks: () => [
      ["name", checkName(name, "Nhập tên danh mục")],
      ["position", checkCount(position, maxPosition)],
    ],
    send: () => {
      const body = { name: name.trim(), position: parseCount(position, maxPosition) ?? 0, active };
      if (!item) return ok(api.POST("/v1/categories", { body }));
      const { id, version } = item;
      return ok(api.PUT("/v1/categories/{id}", { params: { path: { id } }, body: { ...body, version } }));
    },
    put: putCategory,
    find: ({ categories }) => categories,
  });
  const { form, busy } = editor;
  const selling = menu.products.filter((p) => p.active && p.category_id === item?.id).length;

  return (
    <EditorFrame editor={editor} onLeave={onLeave}>
      <Input
        label="Tên danh mục"
        // oxlint-disable-next-line jsx-a11y/no-autofocus -- Form mở từ một nút, nên focus vào ô đầu tiên.
        autoFocus
        {...form.input("name", name, setName, (text) => checkName(text, ""))}
      />
      <Input
        label="Thứ tự"
        inputMode="numeric"
        {...form.input("position", position, setPosition, (text) => checkCount(text, maxPosition))}
      />
      <Checkbox label="Đang bán" checked={active} onChange={setActive} disabled={busy} />
      {!active && selling > 0 && (
        <Notice tone="warning" icon={EyeSlashIcon}>
          {selling} món đang bán sẽ bị ẩn
        </Notice>
      )}
    </EditorFrame>
  );
}
