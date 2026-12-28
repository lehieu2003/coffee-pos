import type { RefObject } from "react";
import { enterDetail } from "@/shared/ui/enterDetail";
import { Status } from "@/shared/ui/Status";
import { type Column, Table, type TableHandle } from "@/shared/ui/Table";
import { roleNames } from "../model/roles";
import type { Staff } from "../model/staff";

interface StaffTableProps {
  staff: Staff[];
  /** Người đang mở ở khung chi tiết. */
  selected: string | null;
  onSelect: (person: Staff) => void;
  ref: RefObject<TableHandle | null>;
}

const columns: Column<Staff>[] = [
  {
    title: "Tên",
    cell: ({ display_name }) => <span className="max-w-full font-semibold wrap-break-word">{display_name}</span>,
  },
  {
    title: "Tên đăng nhập",
    extra: true,
    cell: ({ username }) => <span className="max-w-full wrap-break-word">{username}</span>,
  },
  { title: "Vai trò", size: "column", extra: true, cell: ({ roles }) => roleNames(roles) },
  {
    title: "Trạng thái",
    size: "column",
    cell: ({ active }) =>
      active ? <Status tone="success">Đang làm việc</Status> : <Status tone="neutral">Đã khóa</Status>,
  },
];

/** Bảng nhân viên; người đã khóa nằm trong nhóm riêng ở cuối. */
export function StaffTable({ staff, selected, onSelect, ref }: StaffTableProps) {
  const working = staff.filter(({ active }) => active);
  const locked = staff.filter(({ active }) => !active);
  return (
    <Table
      ref={ref}
      label="Nhân viên"
      columns={columns}
      groups={[
        { title: `Đang làm việc (${working.length})`, rows: working },
        { title: `Đã khóa (${locked.length})`, rows: locked },
      ]}
      rowKey={({ id }) => id}
      rowLabel={({ display_name, active }) => (active ? display_name : `${display_name}, đã khóa`)}
      selected={selected}
      onSelect={onSelect}
      onEnter={enterDetail}
    />
  );
}
