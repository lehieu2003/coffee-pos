import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { type FormEvent, useState } from "react";
import { useUnsaved } from "@/platform/unsaved";
import { useForm } from "@/shared/hooks/useForm";
import { Primary } from "@/shared/ui/Button";
import { Input } from "@/shared/ui/Input";
import { Notice } from "@/shared/ui/Notice";
import { cashProblem, cashValue, tidyCash } from "../model/cash";

interface OpenFormProps {
  busy: boolean;
  /** Lỗi của lần gửi vừa rồi. */
  failure: string;
  onOpen: (openingCash: number) => void;
}

/** Chưa mở ca: nhập tiền đầu ca rồi mở. */
export function OpenForm({ busy, failure, onOpen }: OpenFormProps) {
  const [cash, setCash] = useState("");
  const form = useForm(busy);
  const field = form.input("opening_cash", cash, setCash, cashProblem);
  useUnsaved(cash !== "" && !busy && "Bỏ tiền đầu ca đang nhập?");
  const submit = (event: FormEvent) => {
    event.preventDefault();
    const value = cashValue(cash);
    if (busy || !form.check([["opening_cash", cashProblem(cash)]]) || value === null) return;
    onOpen(value);
  };
  return (
    <form noValidate onSubmit={submit} className="m-auto flex w-card max-w-full flex-col gap-16">
      <h2 className="text-heading font-semibold">Chưa mở ca</h2>
      <Input
        label="Tiền đầu ca"
        numeric
        inputMode="numeric"
        {...field}
        onBlur={() => {
          setCash(tidyCash(cash));
          field.onBlur();
        }}
      />
      {failure && (
        <Notice tone="danger" icon={WarningCircleIcon} alert>
          {failure}
        </Notice>
      )}
      <Primary label="Mở ca" busy={busy} busyLabel="Đang mở…" submit wide />
    </form>
  );
}
