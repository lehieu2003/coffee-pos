import { ArrowDownIcon } from "@phosphor-icons/react/dist/csr/ArrowDown";
import { ArrowUpIcon } from "@phosphor-icons/react/dist/csr/ArrowUp";
import { IconButton, Secondary } from "@/shared/ui/Button";
import type { Form } from "@/shared/hooks/useForm";

/** Chuyển phần tử ở `from` đến `to`. */
export function moved<T>(list: readonly T[], from: number, to: number): T[] {
  const next = [...list];
  next.splice(to, 0, ...next.splice(from, 1));
  return next;
}

interface MoverProps {
  form: Form;
  /** Tên của dòng trong `form`, để đưa focus theo dòng. */
  field: string;
  /** Cách gọi dòng này, như "size 2". */
  name: string;
  index: number;
  count: number;
  busy: boolean;
  onMove: (to: number) => void;
  onRemove: () => void;
}

/** Ba nút chuyển lên, chuyển xuống và bỏ của một dòng. */
export function Mover({ form, field, name, index, count, busy, onMove, onRemove }: MoverProps) {
  const move = (to: number) => {
    onMove(to);
    // Nút ở đầu hoặc cuối danh sách bị khóa và mất focus, nên chuyển sang nút còn lại.
    const up = to < index ? to > 0 : to === count - 1;
    form.focus(`${field}.${up ? "up" : "down"}`);
  };
  return (
    <>
      <IconButton
        icon={ArrowUpIcon}
        label={`Chuyển ${name} lên`}
        disabled={busy || index === 0}
        onClick={() => move(index - 1)}
        ref={form.control(`${field}.up`)}
      />
      <IconButton
        icon={ArrowDownIcon}
        label={`Chuyển ${name} xuống`}
        disabled={busy || index === count - 1}
        onClick={() => move(index + 1)}
        ref={form.control(`${field}.down`)}
      />
      <Secondary label="Bỏ" name={`Bỏ ${name}`} disabled={busy} onClick={onRemove} />
    </>
  );
}
