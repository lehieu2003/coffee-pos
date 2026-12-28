import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, test, vi } from "vitest";
import { PencilSimpleIcon } from "@phosphor-icons/react/dist/csr/PencilSimple";
import { DangerOutline, Primary, Secondary } from "./Button";
import { IconButton } from "./IconButton";
import { Confirm } from "./Confirm";
import { Detail } from "./Detail";
import { Empty } from "./Empty";
import { Loading } from "./Loading";
import { LoadError } from "./LoadError";
import { Notice } from "./Notice";
import { Stale } from "./Stale";
import { Status } from "./Status";
import { Field } from "./Field";
import { Search } from "./Search";
import { Select } from "./Select";
import { Switch } from "./Switch";
import { toast } from "./toast";
import { Toasts } from "./Toasts";

describe("nút", () => {
  test.each([
    ["chính", Primary],
    ["phụ", Secondary],
    ["nguy hiểm", DangerOutline],
  ])("nút %s đang gửi thì không bấm được, giữ chỗ cho chữ dài hơn và giữ focus", async (_, Button) => {
    const user = userEvent.setup();
    const click = vi.fn<() => void>();
    const { rerender } = render(<Button label="Lưu" busyLabel="Đang lưu…" onClick={click} />);
    await user.click(screen.getByRole("button", { name: "Lưu" }));
    rerender(<Button label="Lưu" busyLabel="Đang lưu…" busy onClick={click} />);
    const busy = screen.getByRole("button", { name: "Đang lưu…" });
    await user.click(busy);
    await user.keyboard("{Enter}");
    expect(click).toHaveBeenCalledTimes(1);
    expect(busy).toHaveFocus();
    expect(busy).toHaveTextContent("LưuĐang lưu…");
  });

  test("bỏ qua phím đang giữ", () => {
    render(<Primary label="Thu tiền" onClick={() => {}} />);
    const button = screen.getByRole("button");
    // fireEvent trả về false khi phím bị chặn, và phím bị chặn thì trình duyệt không bấm nút.
    expect(fireEvent.keyDown(button, { key: "Enter", repeat: true })).toBe(false);
    expect(fireEvent.keyDown(button, { key: " ", repeat: true })).toBe(false);
    expect(fireEvent.keyDown(button, { key: "Enter" })).toBe(true);
    expect(fireEvent.keyDown(button, { key: "Tab", repeat: true })).toBe(true);
  });
});

test("nhiều nút cùng chữ thì có tên đầy đủ riêng", () => {
  render(<Secondary label="Bỏ" name="Bỏ size 2" onClick={() => {}} />);
  expect(screen.getByRole("button", { name: "Bỏ size 2" })).toHaveTextContent("Bỏ");
});

test("nút biểu tượng khóa được", async () => {
  const click = vi.fn<() => void>();
  render(<IconButton label="Sửa nhóm Đá" icon={PencilSimpleIcon} onClick={click} disabled />);
  await userEvent.click(screen.getByRole("button", { name: "Sửa nhóm Đá" }));
  expect(click).not.toHaveBeenCalled();
});

describe("ô nhập", () => {
  test("nhãn và lỗi gắn với ô", () => {
    render(
      <Field label="Ghi chú" error="Ngắn hơn 100 ký tự">
        {(props) => <textarea {...props} />}
      </Field>,
    );
    const box = screen.getByLabelText("Ghi chú");
    expect(box).toBeInvalid();
    expect(box).toHaveAccessibleDescription("Ngắn hơn 100 ký tự");
  });

  test("Esc xóa ô tìm trước, ô trống thì để khung chi tiết dùng", async () => {
    const user = userEvent.setup();
    const close = vi.fn<() => void>();
    function Page() {
      const [query, setQuery] = useState("");
      return (
        <>
          <Search label="Tìm món" placeholder="Tên món" value={query} onChange={setQuery} />
          <Detail title="Sửa món" onClose={close}>
            <p>Nội dung</p>
          </Detail>
        </>
      );
    }
    render(<Page />);
    const box = screen.getByLabelText("Tìm món");
    await user.type(box, "tra");
    await user.keyboard("{Escape}");
    expect(box).toHaveValue("");
    expect(close).not.toHaveBeenCalled();
    await user.keyboard("{Escape}");
    expect(close).toHaveBeenCalledTimes(1);
  });
});

describe("ô chọn", () => {
  const sizes = [
    { id: 1, name: "Nhỏ" },
    { id: 2, name: "Lớn" },
  ];

  test("chọn bằng bàn phím, Esc chỉ đóng danh sách", async () => {
    const user = userEvent.setup();
    const close = vi.fn<() => void>();
    function Page() {
      const [size, setSize] = useState<(typeof sizes)[number] | null>(null);
      return (
        <Detail title="Sửa món" onClose={close}>
          <Select
            label="Cỡ"
            value={size}
            onChange={setSize}
            options={sizes}
            name={(s) => s.name}
            placeholder="Chọn cỡ"
          />
        </Detail>
      );
    }
    render(<Page />);
    const box = screen.getByRole("combobox", { name: "Cỡ" });
    expect(box).toHaveTextContent("Chọn cỡ");
    box.focus();
    await user.keyboard("{Enter}");
    await screen.findByRole("option", { name: "Lớn" });
    await user.keyboard("{Escape}");
    expect(close).not.toHaveBeenCalled();
    expect(screen.queryByRole("option")).toBeNull();
    await user.keyboard("{Enter}");
    await user.click(await screen.findByRole("option", { name: "Lớn" }));
    expect(box).toHaveTextContent("Lớn");
  });

  test("lỗi gắn với ô", () => {
    render(<Select label="Cỡ" value={null} onChange={() => {}} options={sizes} name={(s) => s.name} error="Chọn cỡ" />);
    expect(screen.getByRole("combobox")).toHaveAccessibleDescription("Chọn cỡ");
  });
});

test("bấm chuột vào công tắc thì nó có focus, kể cả trong WebKit", () => {
  render(<Switch label="Hết hàng" checked={false} onChange={() => {}} />);
  fireEvent.click(screen.getByRole("switch"), { detail: 1 });
  expect(screen.getByRole("switch")).toHaveFocus();
});

test("công tắc", async () => {
  const user = userEvent.setup();
  const change = vi.fn<() => void>();
  render(<Switch label="Hết hàng" checked={false} onChange={change} />);
  const box = screen.getByRole("switch", { name: "Hết hàng" });
  expect(box).not.toBeChecked();
  await user.click(box);
  expect(change).toHaveBeenCalledWith(true);
});

describe("hộp xác nhận", () => {
  function Page({
    busy = false,
    failure,
    dangerous = true,
  }: {
    busy?: boolean;
    failure?: string;
    dangerous?: boolean;
  }) {
    const [open, setOpen] = useState(false);
    return (
      <>
        <Secondary label="Khóa" onClick={() => setOpen(true)} />
        <Confirm
          open={open}
          title="Khóa tài khoản Lan (lan)?"
          message="Lan sẽ bị đăng xuất."
          action="Khóa tài khoản"
          busyLabel="Đang khóa…"
          busy={busy}
          failure={failure}
          dangerous={dangerous}
          onConfirm={() => setOpen(false)}
          onCancel={() => setOpen(false)}
        />
      </>
    );
  }

  test("focus nằm ở Hủy khi nguy hiểm, và về nút đã mở khi đóng", async () => {
    const user = userEvent.setup();
    render(<Page />);
    await user.click(screen.getByRole("button", { name: "Khóa" }));
    expect(screen.getByRole("alertdialog", { name: "Khóa tài khoản Lan (lan)?" })).toHaveAccessibleDescription(
      "Lan sẽ bị đăng xuất.",
    );
    expect(screen.getByRole("button", { name: "Hủy" })).toHaveFocus();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.getByRole("button", { name: "Khóa" })).toHaveFocus());
  });

  test("đóng hộp mà việc vừa xong đã đưa focus đi chỗ khác thì không lấy lại", async () => {
    const user = userEvent.setup();
    function Moving() {
      const [open, setOpen] = useState(false);
      const [form, setForm] = useState(false);
      return (
        <>
          <Secondary label="Thêm món" onClick={() => setOpen(true)} />
          {/* oxlint-disable-next-line jsx-a11y/no-autofocus */}
          {form && <input aria-label="Tên món" autoFocus />}
          <Confirm
            open={open}
            title="Bỏ thay đổi?"
            action="Bỏ thay đổi"
            onCancel={() => setOpen(false)}
            onConfirm={() => {
              setOpen(false);
              setForm(true);
            }}
          />
        </>
      );
    }
    render(<Moving />);
    await user.click(screen.getByRole("button", { name: "Thêm món" }));
    await user.click(screen.getByRole("button", { name: "Bỏ thay đổi" }));
    // Hộp trả focus sau khi đóng.
    await act(async () => void (await new Promise((next) => setTimeout(next, 30))));
    expect(screen.getByLabelText("Tên món")).toHaveFocus();
  });

  test("không nguy hiểm thì focus nằm ở nút hành động", async () => {
    const user = userEvent.setup();
    render(<Page dangerous={false} />);
    await user.click(screen.getByRole("button", { name: "Khóa" }));
    expect(screen.getByRole("button", { name: "Khóa tài khoản" })).toHaveFocus();
  });

  test("đang gửi thì không hủy được, và lỗi hiện trong hộp", async () => {
    const user = userEvent.setup();
    const { rerender } = render(<Page />);
    await user.click(screen.getByRole("button", { name: "Khóa" }));
    rerender(<Page busy />);
    await user.keyboard("{Escape}");
    await user.click(screen.getByRole("button", { name: "Hủy" }));
    expect(screen.getByRole("alertdialog")).toBeVisible();
    rerender(<Page failure="Không kết nối được máy chủ." />);
    expect(screen.getByRole("alertdialog")).toHaveTextContent("Không kết nối được máy chủ.");
  });
});

describe("trạng thái", () => {
  test("chỉ báo đang tải sau 300 ms", () => {
    vi.useFakeTimers();
    try {
      render(<Loading />);
      act(() => void vi.advanceTimersByTime(250));
      expect(screen.queryByText("Đang tải")).toBeNull();
      act(() => void vi.advanceTimersByTime(100));
      expect(screen.getByRole("status")).toHaveTextContent("Đang tải");
    } finally {
      vi.useRealTimers();
    }
  });

  test("trống, lỗi và dữ liệu cũ", async () => {
    const user = userEvent.setup();
    const retry = vi.fn<() => void>();
    render(
      <>
        <Empty text="Chưa có nhân viên" action={<Secondary label="Thêm nhân viên" onClick={() => {}} />} />
        <LoadError message="Không kết nối được máy chủ." onRetry={retry} />
        <Status tone="warning">Hết hàng</Status>
        <Notice tone="neutral" icon={null}>
          Đã kết nối
        </Notice>
      </>,
    );
    expect(screen.getByRole("alert")).toHaveTextContent("Không kết nối được máy chủ.");
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(retry).toHaveBeenCalledTimes(1);
  });

  test("dữ liệu cũ: tự tải lại không khóa nút", async () => {
    const user = userEvent.setup();
    const retry = vi.fn<() => void>();
    const { rerender } = render(<Stale busy={false} onRetry={retry} />);
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(retry).toHaveBeenCalledTimes(1);
    rerender(<Stale busy onRetry={retry} />);
    expect(screen.getByRole("button", { name: "Đang tải…" })).toHaveFocus();
  });

  test("lời báo ngắn tự mất, lỗi thì lâu hơn", () => {
    vi.useFakeTimers();
    try {
      render(<Toasts />);
      act(() => {
        toast("Đã lưu");
        toast("Chưa đổi được Bạc xỉu", { description: "Không kết nối được máy chủ", error: true });
      });
      expect(screen.getByRole("status")).toHaveTextContent("Đã lưu");
      act(() => void vi.advanceTimersByTime(5000));
      expect(screen.queryByText("Đã lưu")).toBeNull();
      expect(screen.getByText("Không kết nối được máy chủ")).toBeVisible();
      act(() => void vi.advanceTimersByTime(4000));
      expect(screen.getByRole("status")).toBeEmptyDOMElement();
    } finally {
      vi.useRealTimers();
    }
  });
});
