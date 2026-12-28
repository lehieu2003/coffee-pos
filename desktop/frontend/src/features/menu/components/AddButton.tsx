import { PlusIcon } from "@phosphor-icons/react/dist/csr/Plus";
import type { Ref } from "react";
import { Primary, Secondary } from "@/shared/ui/Button";

const labels = { product: "Thêm món", group: "Thêm nhóm", category: "Thêm danh mục" };

export type AddKind = keyof typeof labels;

export interface Adding {
  /** Nút chính của màn; khung chi tiết đang mở thì "Lưu" mới là nút chính. */
  main: boolean;
  onAdd: (kind: AddKind) => void;
  ref: Ref<HTMLButtonElement>;
}

/** Nút thêm một loại mục. */
export function AddButton({ kind, main, onAdd, ref }: Adding & { kind: AddKind }) {
  const Button = main ? Primary : Secondary;
  return <Button label={labels[kind]} icon={PlusIcon} onClick={() => onAdd(kind)} ref={ref} />;
}
