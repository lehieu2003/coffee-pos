import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRef, useState } from "react";
import { expect, test, vi } from "vitest";
import { Checkbox } from "./Checkbox";

test("có tên, có câu mô tả riêng, và bấm vào chữ cũng đổi được", async () => {
  const user = userEvent.setup();
  function Page() {
    const [on, setOn] = useState(false);
    return <Checkbox label="Thu ngân" description="Bán hàng, thu tiền" checked={on} onChange={setOn} />;
  }
  render(<Page />);
  const box = screen.getByRole("checkbox", { name: "Thu ngân" });
  expect(box).toHaveAccessibleDescription("Bán hàng, thu tiền");
  expect(box).not.toBeChecked();
  await user.click(screen.getByText("Bán hàng, thu tiền"));
  expect(box).toBeChecked();
  box.focus();
  await user.keyboard(" ");
  expect(box).not.toBeChecked();
});

test("báo lỗi của cả nhóm và nhận focus qua ref", () => {
  const ref = createRef<HTMLInputElement>();
  render(
    <>
      <p id="loi">Chọn ít nhất một vai trò</p>
      <Checkbox ref={ref} label="Thu ngân" description="Bán hàng" checked={false} onChange={() => {}} errorId="loi" />
    </>,
  );
  const box = screen.getByRole("checkbox");
  expect(box).toBeInvalid();
  expect(box).toHaveAccessibleDescription("Bán hàng Chọn ít nhất một vai trò");
  ref.current?.focus();
  expect(box).toHaveFocus();
});

test("bị khóa thì không đổi được", async () => {
  const change = vi.fn<() => void>();
  render(<Checkbox label="Đang bán" checked onChange={change} disabled />);
  await userEvent.click(screen.getByText("Đang bán"));
  expect(change).not.toHaveBeenCalled();
});
