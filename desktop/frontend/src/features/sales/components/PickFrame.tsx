import { TrashIcon } from "@phosphor-icons/react/dist/csr/Trash";
import { useEffect, useRef, useState } from "react";
import { selectRule } from "@/features/menu";
import { textLength } from "@/shared/format/text";
import { useForm } from "@/shared/hooks/useForm";
import { Secondary } from "@/shared/ui/Button";
import { FormFrame } from "@/shared/ui/FormFrame";
import { TextArea } from "@/shared/ui/TextArea";
import type { CartItem } from "../cart";
import type { Item } from "../model/catalog";
import {
  checkQuantity,
  isFull,
  maxNote,
  prune,
  sizePart,
  startChoice,
  toCartItem,
  toggle,
  type Unmet,
  unmet,
} from "../model/choice";
import { OptionButton } from "./OptionButton";
import { OptionGroup } from "./OptionGroup";
import { QuantityField } from "./QuantityField";

interface PickFrameProps {
  item: Item;
  /** Món vừa ngừng bán hoặc hết hàng trong lúc khung đang mở; rỗng khi còn bán. */
  gone: string;
  /** Dòng đang sửa; không nêu khi thêm món mới. */
  line?: CartItem;
  /** Trả về câu báo lỗi khi giỏ không nhận. */
  onSave: (item: CartItem) => string;
  onRemove?: () => void;
  onClose: () => void;
}

const checkNote = (note: string) => (textLength(note) > maxNote ? `Ghi chú dài tối đa ${maxNote} ký tự` : "");

/** Câu nói mọi phần chưa đạt, rỗng khi đã đủ. */
function sayUnmet(parts: Unmet[]): string {
  const short = parts.filter((part) => part.max === undefined).map((part) => part.name);
  const over = parts.flatMap(({ name, max }) => (max === undefined ? [] : `${name}: chỉ chọn tối đa ${max}`));
  return [...(short.length > 0 ? [`Còn thiếu: ${short.join(", ")}`] : []), ...over].join(". ");
}

/** Khung chọn size, tùy chọn, số lượng và ghi chú, cho món mới hoặc cho một dòng trong đơn. */
export function PickFrame({ item, gone, line, onSave, onRemove, onClose }: PickFrameProps) {
  const [draft, setDraft] = useState(() => startChoice(item, line));
  const [quantity, setQuantity] = useState(String(draft.quantity));
  const [known, setKnown] = useState(line?.quantity);
  if (line && line.quantity !== known) {
    // Thu ngân vừa chạm thêm chính món này: cộng phần đó vào số đang thấy, để "Lưu" không ghi đè nó.
    const added = line.quantity - (known ?? 0);
    setKnown(line.quantity);
    setQuantity((text) => (checkQuantity(text) ? text : String(Number(text) + added)));
  }
  const [tried, setTried] = useState(false);
  const [refused, setRefused] = useState("");
  const form = useForm(false);
  const first = useRef<HTMLButtonElement>(null);
  const save = useRef<HTMLButtonElement>(null);
  useEffect(() => (first.current ?? save.current)?.focus(), []);

  // Menu có thể đổi trong lúc chọn: những gì vừa hết thì không còn được tính là đã chọn.
  const choice = prune(item, draft);
  const { product, groups } = item;
  const wrong = unmet(item, choice);
  const change = (patch: Partial<typeof draft>) => {
    setDraft({ ...choice, ...patch });
    setRefused("");
  };
  /** Điểm đến của focus khi một phần chưa đạt là lựa chọn đầu tiên bấm được, hoặc cái đầu tiên đang chọn khi phải bỏ bớt. */
  const mark = (part: string, isFirst: boolean) => (element: HTMLButtonElement | null) => {
    if (isFirst) form.control(part)(element);
  };

  const submit = () => {
    setTried(true);
    if (gone) return;
    const ok = form.check([
      ["quantity", checkQuantity(quantity)],
      ["note", checkNote(choice.note)],
    ]);
    if (wrong[0] !== undefined) form.focus(wrong[0].id);
    const chosen = toCartItem(item, { ...choice, quantity: Number(quantity) });
    if (ok && wrong.length === 0 && chosen) setRefused(onSave(chosen));
  };

  const lacks = (part: string) => tried && wrong.some(({ id }) => id === part);
  const failure = gone || refused || (tried ? sayUnmet(wrong) : "");
  return (
    <FormFrame
      title={product.name}
      busy={false}
      saving={false}
      failure={failure}
      save={line ? "Lưu" : "Thêm vào đơn"}
      saveRef={save}
      onSubmit={submit}
      onClose={onClose}
    >
      <OptionGroup title={sizePart.name} rule="Chọn 1" error={lacks(sizePart.id) ? "Chưa chọn" : ""}>
        {product.variants.map((v, i) => (
          <OptionButton
            key={v.id}
            name={v.name}
            price={v.price}
            chosen={v.id === choice.variant}
            onClick={() => change({ variant: v.id })}
            ref={(element) => {
              if (i === 0) first.current = element;
              mark(sizePart.id, i === 0)(element);
            }}
          />
        ))}
      </OptionGroup>
      {groups.map((group) => {
        const open = group.modifiers.filter((m) => !m.sold_out);
        const short = open.length < group.min_select;
        const over = wrong.find(({ id }) => id === group.id)?.max;
        const target = over === undefined ? open[0] : open.find((m) => choice.modifiers.includes(m.id));
        const error = short
          ? "Không còn đủ lựa chọn để bán"
          : over !== undefined
            ? `Chỉ chọn tối đa ${over}`
            : lacks(group.id)
              ? "Chưa chọn đủ"
              : "";
        return (
          <OptionGroup key={group.id} title={group.name} rule={selectRule(group)} error={error}>
            {group.modifiers.map((m) => {
              const chosen = choice.modifiers.includes(m.id);
              return (
                <OptionButton
                  key={m.id}
                  name={m.name}
                  price={m.price}
                  extra
                  chosen={chosen}
                  soldOut={m.sold_out}
                  disabled={!chosen && isFull(group, choice.modifiers)}
                  onClick={() => change({ modifiers: toggle(group, choice.modifiers, m.id) })}
                  ref={mark(group.id, m === target)}
                />
              );
            })}
          </OptionGroup>
        );
      })}
      <QuantityField
        value={quantity}
        onChange={(text) => {
          setQuantity(text);
          form.setError("quantity", "");
        }}
        error={form.error("quantity")}
        ref={form.control("quantity")}
      />
      <TextArea
        label="Ghi chú"
        rows={2}
        value={choice.note}
        onChange={(note) => {
          change({ note });
          form.setError("note", "");
        }}
        error={form.error("note")}
        ref={form.control("note")}
      />
      {onRemove && <Secondary label="Bỏ khỏi đơn" icon={TrashIcon} onClick={onRemove} />}
    </FormFrame>
  );
}
