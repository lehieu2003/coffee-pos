import type { RefObject } from "react";
import { formatTime } from "@/shared/format/time";
import { Status } from "@/shared/ui/Status";
import { type Column, Table, type TableHandle } from "@/shared/ui/Table";
import { closedText, describeDifference, shiftTitle, type Shift } from "../model/shift";

const running = { OPEN: "Đang bán", COUNTING: "Đang đếm két", CLOSED: "" };

const columns: Column<Shift>[] = [
  {
    title: "Mở ca",
    cell: ({ opened_at, opened_by }) => (
      <>
        <span className="font-semibold">{formatTime(opened_at)}</span>
        <span className="max-w-full text-small wrap-break-word text-muted">{opened_by.display_name}</span>
      </>
    ),
  },
  {
    title: "Chốt ca",
    extra: true,
    cell: (shift) => <span className="max-w-full wrap-break-word">{closedText(shift) || running[shift.status]}</span>,
  },
  { title: "Số lần đếm", size: "column", extra: true, end: true, cell: ({ counts }) => `${counts.length} lần` },
  {
    title: "Chênh lệch",
    size: "column",
    cell: ({ status, result }) => {
      if (!result) return <Status tone="neutral">{running[status]}</Status>;
      const { text, tone } = describeDifference(result.difference);
      return <Status tone={tone}>{text}</Status>;
    },
  },
];

interface HistoryTableProps {
  shifts: Shift[];
  selected: string | null;
  onSelect: (shift: Shift) => void;
  ref: RefObject<TableHandle | null>;
}

/** Các ca, mở gần nhất trước. */
export function HistoryTable({ shifts, selected, onSelect, ref }: HistoryTableProps) {
  return (
    <Table
      ref={ref}
      label="Lịch sử ca"
      columns={columns}
      groups={[{ rows: shifts }]}
      rowKey={({ id }) => id}
      rowLabel={shiftTitle}
      selected={selected}
      onSelect={onSelect}
    />
  );
}
