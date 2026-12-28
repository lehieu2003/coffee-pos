import type { Form } from "@/shared/hooks/useForm";
import { formatMoney } from "@/shared/format/money";
import { Input } from "@/shared/ui/Input";
import { denominations, type Draft, noteCount, noteProblem } from "../model/draft";

interface NotesGridProps {
  notes: Draft["notes"];
  onChange: (notes: Draft["notes"]) => void;
  form: Form;
}

/** Số tờ của từng mệnh giá; dưới mỗi ô là thành tiền. */
export function NotesGrid({ notes, onChange, form }: NotesGridProps) {
  return (
    <fieldset>
      <legend className="mb-8 text-muted">Số tờ của từng mệnh giá</legend>
      <div className="grid grid-cols-5 gap-12 @max-split:grid-cols-3">
        {denominations.map((value) => {
          const text = notes[value] ?? "";
          const count = noteCount(text);
          return (
            <Input
              key={value}
              label={formatMoney(value)}
              hint={`= ${formatMoney(value * (count ?? 0))}`}
              numeric
              inputMode="numeric"
              autoComplete="off"
              {...form.input(String(value), text, (next) => onChange({ ...notes, [value]: next }), noteProblem)}
            />
          );
        })}
      </div>
    </fieldset>
  );
}
