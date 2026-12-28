import { InfoIcon } from "@phosphor-icons/react/dist/csr/Info";
import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { type FormEvent, type ReactNode, useState } from "react";
import { formatMoney } from "@/shared/format/money";
import { formatTime } from "@/shared/format/time";
import { type Check, useForm } from "@/shared/hooks/useForm";
import { Primary, Secondary } from "@/shared/ui/Button";
import { Confirm } from "@/shared/ui/Confirm";
import { Header } from "@/shared/ui/Header";
import { Input } from "@/shared/ui/Input";
import { Notice } from "@/shared/ui/Notice";
import { TabPanel } from "@/shared/ui/TabPanel";
import { Tabs } from "@/shared/ui/Tabs";
import { cashProblem, tidyCash } from "../model/cash";
import { denominations, type Draft, isBlank, noteProblem, tally, withoutCount } from "../model/draft";
import type { Shift } from "../model/shift";
import { NotesGrid } from "./NotesGrid";

const ways = [
  { id: "notes", label: "Theo mệnh giá" },
  { id: "total", label: "Nhập tổng" },
];

interface CountFormProps {
  shift: Shift;
  draft: Draft;
  onDraft: (draft: Draft) => void;
  busy: boolean;
  failure: string;
  /** Đơn phải xử lý trước; có nó thì chưa ghi lần đếm được. */
  waiting: ReactNode;
  onCount: (countedCash: number) => void;
  onBack: () => void;
}

/** Bước đếm két. Không chỗ nào ở đây nói về số đáng có, kể cả khi đếm lại. */
export function CountForm({ shift, draft, onDraft, busy, failure, waiting, onCount, onBack }: CountFormProps) {
  const form = useForm(busy);
  const [asking, setAsking] = useState<number | null>(null);
  const [countsBefore] = useState(shift.counts.length);
  const first = shift.status === "OPEN";
  const added = shift.counts.length > countsBefore ? shift.counts.at(-1) : undefined;
  const sum = tally(draft);

  const problems = (): Check[] => {
    if (draft.by === "total") return [["total", cashProblem(draft.total)]];
    const checks = denominations.map((value): Check => [String(value), noteProblem(draft.notes[value] ?? "")]);
    const empty = sum === null && checks.every(([, message]) => message === "");
    return empty ? [[String(denominations[0]), "Nhập số tờ của ít nhất một mệnh giá"]] : checks;
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (!busy && !waiting && form.check(problems()) && sum !== null) setAsking(sum);
  };
  const totalField = form.input("total", draft.total, (total) => onDraft({ ...draft, total }), cashProblem);

  return (
    <div className="@container h-full w-full">
      <form noValidate onSubmit={submit} className="flex h-full flex-col @max-split:overflow-y-auto">
        <div className="flex min-h-0 grow flex-col gap-16 overflow-y-auto p-24 @max-split:shrink-0 @max-split:overflow-visible">
          <Header title="Đếm két" action={<Secondary label="Quay lại" disabled={busy} onClick={onBack} />} />
          {first && (
            <Notice tone="warning" icon={WarningCircleIcon}>
              Bắt đầu đếm là ngừng bán. Ghi lần đếm xong thì ca này không quay lại bán được.
            </Notice>
          )}
          {added && (
            <Notice tone="neutral" icon={InfoIcon}>
              {added.counted_by.display_name} vừa ghi một lần đếm lúc {formatTime(added.counted_at)}
            </Notice>
          )}
          {waiting}
          <Tabs
            label="Cách đếm"
            tabs={ways}
            value={draft.by}
            onChange={(by) => onDraft({ ...draft, by: by === "total" ? "total" : "notes" })}
          />
          <TabPanel tab={draft.by}>
            {draft.by === "notes" ? (
              <NotesGrid notes={draft.notes} onChange={(notes) => onDraft({ ...draft, notes })} form={form} />
            ) : (
              <div className="w-card max-w-full">
                <Input
                  label="Tổng tiền trong két"
                  numeric
                  inputMode="numeric"
                  {...totalField}
                  onBlur={() => {
                    onDraft({ ...draft, total: tidyCash(draft.total) });
                    totalField.onBlur();
                  }}
                />
              </div>
            )}
            {!isBlank(draft) && (
              <div>
                <Secondary label="Xóa số đã nhập" disabled={busy} onClick={() => onDraft(withoutCount(draft))} />
              </div>
            )}
          </TabPanel>
        </div>
        <div className="flex shrink-0 flex-col gap-12 border-t border-line px-24 py-16">
          {failure && (
            <Notice tone="danger" icon={WarningCircleIcon} alert>
              {failure}
            </Notice>
          )}
          <div className="flex flex-wrap items-center justify-end gap-24">
            <span>Tổng đếm được</span>
            <output aria-label="Tổng đếm được" className="digits text-total font-bold">
              {sum === null ? "–" : formatMoney(sum)}
            </output>
            <Primary label="Ghi lần đếm" busyLabel="Đang ghi…" busy={busy} disabled={Boolean(waiting)} submit large />
          </div>
        </div>
        <Confirm
          open={asking !== null}
          title={`${first ? "Ngừng bán và ghi" : "Ghi"} lần đếm ${formatMoney(asking ?? 0)}?`}
          message={`${first ? "Ca này sẽ không quay lại bán được, và không thu, chi khác được nữa. " : ""}Mọi lần đếm đều được lưu, kể cả khi đếm lại.`}
          action={first ? "Ngừng bán và ghi" : "Ghi lần đếm"}
          dangerous={first}
          onConfirm={() => {
            setAsking(null);
            if (asking !== null) onCount(asking);
          }}
          onCancel={() => setAsking(null)}
        />
      </form>
    </div>
  );
}
