import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, test, vi } from "vitest";
import { Switch } from "./switch";
import { type Column, Table } from "./table";

interface Person {
  id: string;
  name: string;
}
const people = ["An", "Bình", "Chi"].map((name) => ({ id: name, name }));
const sold = vi.fn<(on: boolean) => void>();
const columns: Column<Person>[] = [
  { title: "Tên", cell: (p) => p.name },
  {
    title: "Hết hàng",
    size: "column",
    cell: (p, tabIndex) => <Switch label={`Hết hàng: ${p.name}`} checked={false} onChange={sold} tabIndex={tabIndex} />,
  },
];
const enter = vi.fn<() => void>();

function Page({ stay = false }: { stay?: boolean }) {
  const [selected, select] = useState<string | null>(null);
  return (
    <Table
      label="Nhân viên"
      columns={columns}
      groups={[
        { title: "Đang làm việc (2)", rows: people.slice(0, 2) },
        { title: "Đã khóa (1)", rows: people.slice(2) },
      ]}
      rowKey={(p) => p.id}
      rowLabel={(p) => p.name}
      selected={selected}
      onSelect={(p) => !stay && select(p.id)}
      onEnter={enter}
    />
  );
}
const row = (name: string) => screen.getByRole("row", { name });

describe("bảng chọn được hàng", () => {
  test("bấm vào hàng thì chọn, bấm công tắc trong hàng thì không", async () => {
    const user = userEvent.setup();
    render(<Page />);
    await user.click(screen.getByRole("switch", { name: "Hết hàng: An" }));
    expect(sold).toHaveBeenCalledWith(true);
    expect(row("An")).toHaveAttribute("aria-selected", "false");
    await user.click(within(row("Bình")).getByText("Bình"));
    expect(row("Bình")).toHaveAttribute("aria-selected", "true");
    expect(row("Bình")).toHaveFocus();
  });

  test("bàn phím: một điểm dừng Tab, mũi tên chọn hàng kế qua cả nhóm, Enter vào khung chi tiết", async () => {
    const user = userEvent.setup();
    render(<Page />);
    await user.tab();
    expect(row("An")).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(row("An")).toHaveAttribute("aria-selected", "true");
    await user.keyboard("{ArrowDown}{ArrowDown}");
    expect(row("Chi")).toHaveAttribute("aria-selected", "true");
    expect(row("Chi")).toHaveFocus();
    await user.keyboard("{ArrowDown}");
    expect(row("Chi")).toHaveFocus();
    await user.keyboard("{Home}");
    expect(row("An")).toHaveFocus();
    await user.keyboard("{End}{Enter}");
    expect(enter).toHaveBeenCalledTimes(1);
    // Tab đi vào công tắc của đúng hàng này rồi ra khỏi bảng.
    await user.tab();
    expect(screen.getByRole("switch", { name: "Hết hàng: Chi" })).toHaveFocus();
    await user.tab();
    expect(document.body).toHaveFocus();
  });

  test("Enter đang giữ không mở và không vào khung", () => {
    render(<Page />);
    fireEvent.keyDown(row("An"), { key: "Enter", repeat: true });
    expect(row("An")).toHaveAttribute("aria-selected", "false");
  });

  test("màn hình chưa cho chọn thì focus ở nguyên hàng cũ", async () => {
    const user = userEvent.setup();
    render(<Page stay />);
    await user.tab();
    await user.keyboard("{ArrowDown}");
    expect(row("An")).toHaveFocus();
    expect(row("Bình")).toHaveAttribute("aria-selected", "false");
  });
});

test("bảng chỉ xem: hàng không nhận focus, vùng cuộn thì có", async () => {
  const user = userEvent.setup();
  const plain: Column<Person>[] = [{ title: "Tên", cell: (p) => p.name }];
  render(
    <Table
      label="Danh sách món"
      columns={plain}
      groups={[{ rows: people }]}
      rowKey={(p) => p.id}
      rowLabel={(p) => p.name}
    />,
  );
  expect(row("An")).not.toHaveAttribute("tabindex");
  expect(row("An")).not.toHaveAttribute("aria-selected");
  await user.tab();
  expect(screen.getByRole("table", { name: "Danh sách món" })).toHaveFocus();
});
