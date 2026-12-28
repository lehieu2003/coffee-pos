import { PlusIcon } from "@phosphor-icons/react/dist/csr/Plus";
import { UsersIcon } from "@phosphor-icons/react/dist/csr/Users";
import { useRef, useState } from "react";
import { Primary, Secondary } from "@/shared/ui/Button";
import { Header } from "@/shared/ui/Header";
import { Page } from "@/shared/ui/Page";
import { Empty } from "@/shared/ui/Empty";
import { Loading } from "@/shared/ui/Loading";
import { LoadError } from "@/shared/ui/LoadError";
import { Stale } from "@/shared/ui/Stale";
import { Search } from "@/shared/ui/Search";
import type { TableHandle } from "@/shared/ui/Table";
import { usePanel } from "@/platform/usePanel";
import { useReturnFocus } from "@/shared/hooks/useReturnFocus";
import type { Screen } from "@/platform/screen";
import { FormPanel, type Subject } from "./components/FormPanel";
import { matchesStaff, type Staff } from "./model/staff";
import { StaffTable } from "./components/StaffTable";
import { useStaff } from "./api/useStaff";

/** Màn quản lý nhân viên. */
export function StaffScreen() {
  const data = useStaff();
  const { data: staff } = data;
  const [query, setQuery] = useState("");
  const { panel, saving, isSaving, open, guard, close } = usePanel<Subject>();
  const selected = panel?.kind === "create" ? null : (panel?.person.id ?? null);

  const table = useRef<TableHandle>(null);
  const add = useRef<HTMLButtonElement>(null);
  const search = useRef<HTMLInputElement>(null);
  /** `row` là hàng nhận focus, null là nút thêm; `reveal` là hàng chỉ cần thấy được. */
  const returnFocus = useReturnFocus<{ row: string | null; reveal?: string }>(
    () => data.peek() === staff,
    ({ row, reveal }) => {
      if (reveal) table.current?.reveal(reveal);
      if (row === null || !(table.current?.focus(row) || table.current?.focus())) add.current?.focus();
    },
  );

  const create = () => guard(() => open({ kind: "create" }));
  /** Mở khung sửa theo danh sách đang hiện, rồi đọc lại danh sách: người khác có thể vừa đổi. */
  const edit = (id: string) => {
    const person = data.peek()?.find((p) => p.id === id);
    if (!person) return;
    open({ kind: "edit", person });
    data.reload();
  };
  const done = () => {
    close();
    returnFocus({ row: selected });
  };
  const saved = (person: Staff) => {
    data.saved(person);
    // Bỏ chữ tìm đang che người vừa lưu.
    setQuery((now) => (matchesStaff(person, now) ? now : ""));
    returnFocus({ row: selected, reveal: person.id });
  };

  const shown = staff?.filter((person) => matchesStaff(person, query)) ?? [];
  // Khung chi tiết đang mở thì nút chính nằm trong khung.
  const Add = panel ? Secondary : Primary;
  return (
    <Page
      detail={
        panel && (
          <FormPanel
            panel={panel}
            open={open}
            guard={guard}
            onEdit={(id) => {
              edit(id);
              returnFocus({ row: id });
            }}
            data={data}
            savingKey={saving}
            isSaving={isSaving}
            onLeave={() => guard(done)}
            onDone={done}
            onSaved={saved}
            onLocked={({ id }) => returnFocus({ row: id })}
          />
        )
      }
    >
      <Header title="Nhân viên" action={<Add label="Thêm nhân viên" icon={PlusIcon} onClick={create} ref={add} />} />
      {data.failure && <LoadError message={data.failure.message} onRetry={data.retry} />}
      {!staff && !data.failure && <Loading />}
      {staff?.length === 0 && (
        <Empty text="Chưa có nhân viên" action={<Secondary label="Thêm nhân viên đầu tiên" onClick={create} />} />
      )}
      {staff && staff.length > 0 && (
        <>
          <div className="w-full max-w-detail shrink-0">
            <Search
              label="Tìm nhân viên"
              placeholder="Tên hoặc tên đăng nhập"
              value={query}
              onChange={setQuery}
              ref={search}
            />
          </div>
          {shown.length > 0 ? (
            <StaffTable ref={table} staff={shown} selected={selected} onSelect={({ id }) => guard(() => edit(id))} />
          ) : (
            <Empty
              text="Không tìm thấy nhân viên nào"
              action={
                <Secondary
                  label="Xóa tìm kiếm"
                  onClick={() => {
                    setQuery("");
                    // Nút này sắp biến mất.
                    search.current?.focus();
                  }}
                />
              }
            />
          )}
        </>
      )}
      {/* Dưới cùng, để báo lỗi không xô bảng. */}
      {data.stale && <Stale busy={data.retrying} onRetry={data.retry} />}
    </Page>
  );
}

export default {
  id: "staff",
  title: "Nhân viên",
  permission: "staff.manage",
  order: 50,
  icon: UsersIcon,
  component: StaffScreen,
} satisfies Screen;
