import { useState } from "react";
import { useUnsaved } from "@/platform/unsaved";
import { useForm } from "@/shared/hooks/useForm";
import { FormFrame } from "@/shared/ui/FormFrame";
import { Input } from "@/shared/ui/Input";
import { cashProblem, cashValue, tidyCash } from "../model/cash";
import { type MovementKind, movementNames } from "../model/shift";
import { reasonProblem } from "../model/text";

const texts = {
  in: { save: "Ghi khoản thu", leave: "Bỏ khoản thu đang nhập?" },
  out: { save: "Ghi khoản chi", leave: "Bỏ khoản chi đang nhập?" },
};
const amountProblem = (text: string) => cashProblem(text, 1);

interface MovementFormProps {
  kind: MovementKind;
  busy: boolean;
  failure: string;
  onSave: (amount: number, reason: string) => void;
  onClose: () => void;
}

/** Ghi một khoản thu khác hoặc chi khác. */
export function MovementForm({ kind, busy, failure, onSave, onClose }: MovementFormProps) {
  const [amount, setAmount] = useState("");
  const [reason, setReason] = useState("");
  const form = useForm(busy);
  const { save, leave } = texts[kind];
  useUnsaved((amount !== "" || reason.trim() !== "") && !busy && leave);
  const field = form.input("amount", amount, setAmount, amountProblem);
  const submit = () => {
    const value = cashValue(amount);
    const fine = form.check([
      ["amount", amountProblem(amount)],
      ["reason", reasonProblem(reason)],
    ]);
    if (busy || !fine || value === null) return;
    onSave(value, reason.trim());
  };
  return (
    <FormFrame
      title={movementNames[kind]}
      busy={busy}
      saving={busy}
      failure={failure}
      save={save}
      savingLabel="Đang ghi…"
      saveRef={form.control("save")}
      onSubmit={submit}
      onClose={onClose}
    >
      <Input
        label="Số tiền"
        numeric
        inputMode="numeric"
        // oxlint-disable-next-line jsx-a11y/no-autofocus -- Khung vừa mở để nhập.
        autoFocus
        {...field}
        onBlur={() => {
          setAmount(tidyCash(amount));
          field.onBlur();
        }}
      />
      <Input label="Lý do" {...form.input("reason", reason, setReason, reasonProblem)} />
    </FormFrame>
  );
}
