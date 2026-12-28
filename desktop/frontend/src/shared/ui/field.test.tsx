import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRef, useState } from "react";
import { expect, test, vi } from "vitest";
import { Input } from "./Input";
import { Password } from "./Password";
import { TextArea } from "./TextArea";
import { Select } from "./Select";

test("ô nhiều dòng: nhãn, lỗi, và Enter xuống dòng chứ không gửi form", async () => {
  const user = userEvent.setup();
  const submit = vi.fn<() => void>();
  const ref = createRef<HTMLTextAreaElement>();
  function Page() {
    const [note, setNote] = useState("");
    return (
      <form onSubmit={submit}>
        <TextArea ref={ref} label="Mô tả" value={note} onChange={setNote} error="Mô tả dài tối đa 500 ký tự" />
        <button>Lưu</button>
      </form>
    );
  }
  render(<Page />);
  const box = screen.getByRole("textbox", { name: "Mô tả" });
  expect(box).toBeInvalid();
  expect(box).toHaveAccessibleDescription("Mô tả dài tối đa 500 ký tự");
  await user.type(box, "Sữa{Enter}đá");
  expect(box).toHaveValue("Sữa\nđá");
  expect(submit).not.toHaveBeenCalled();
  expect(ref.current).toBe(box);
});

test("quy tắc của ô luôn hiện, và được đọc trước lỗi", () => {
  render(
    <>
      <Input label="Tên đăng nhập" hint="2 đến 50 ký tự" value="" onChange={() => {}} error="Nhập tên đăng nhập" />
      <Password label="Mật khẩu" hint="Từ 10 đến 128 ký tự" value="" onChange={() => {}} />
    </>,
  );
  expect(screen.getByLabelText("Tên đăng nhập")).toHaveAccessibleDescription("2 đến 50 ký tự Nhập tên đăng nhập");
  expect(screen.getByLabelText("Mật khẩu")).toHaveAccessibleDescription("Từ 10 đến 128 ký tự");
});

test("ô chọn nhận focus qua ref", () => {
  const ref = createRef<HTMLButtonElement>();
  render(<Select ref={ref} label="Danh mục" value={null} onChange={() => {}} options={["Trà"]} name={(x) => x} />);
  ref.current?.focus();
  expect(screen.getByRole("combobox", { name: "Danh mục" })).toHaveFocus();
});
