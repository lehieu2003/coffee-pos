import { act, screen, waitFor } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import { fakeClock } from "@/test/list";
import { button, collect, line, lines, open, rest, total } from "./testing";

fakeClock();

const names = () => lines().map((row) => row.querySelector("button")?.textContent);
const three = async () => {
  const view = await open();
  await view.add("Cà phê sữa đá");
  await view.add("Trà đá");
  await view.add("Trà đào");
  await view.click("50% đường");
  await view.click("Thêm vào đơn");
  await rest();
  return view;
};

test("bấm đúp nút bỏ chỉ bỏ một món; bỏ món kế thì phải bấm riêng", async () => {
  const { user } = await three();
  const bin = line(0).getByRole("button", { name: "Bỏ Cà phê sữa đá" });
  await user.click(bin);
  await user.click(line(0).getByRole("button", { name: "Bỏ Trà đá" }));
  await user.click(line(0).getByRole("button", { name: "Bỏ Trà đá" }));
  expect(lines()).toHaveLength(2);
  await rest();
  await user.click(line(0).getByRole("button", { name: "Bỏ Trà đá" }));
  expect(names()).toEqual([expect.stringContaining("Trà đào")]);
});

test("bấm bớt liên tiếp thì dừng ở 1; thêm lại thì được ngay", async () => {
  const { user, add } = await open();
  await add();
  await add();
  await add("Trà đá");
  await user.click(line(0).getByRole("button", { name: /^Bớt một/ }));
  await user.click(line(0).getByRole("button", { name: /^Bỏ/ }));
  await user.click(line(0).getByRole("button", { name: /^Bỏ/ }));
  expect(lines()).toHaveLength(2);
  expect(line(0).getByText("1")).toBeInTheDocument();
  await user.click(line(0).getByRole("button", { name: /^Thêm một/ }));
  expect(line(0).getByText("2")).toBeInTheDocument();
});

test("hoàn tác đưa đúng dòng về đúng chỗ, và chỗ đó được giữ đến lúc ấy", async () => {
  const { user, click } = await three();
  await user.click(line(1).getByRole("button", { name: "Bỏ Trà đá" }));
  const order = screen.getByRole("list", { name: "Món trong đơn" });
  expect(order.children).toHaveLength(3);
  expect(order.children[1]).toHaveTextContent("Đã bỏ Trà đá");
  expect(button("Hoàn tác bỏ Trà đá")).toHaveFocus();
  await rest();
  await click("Hoàn tác bỏ Trà đá");
  expect(names()).toEqual([
    expect.stringContaining("Cà phê sữa đá"),
    expect.stringContaining("Trà đá"),
    expect.stringContaining("Trà đào"),
  ]);
  expect(line(1).getByRole("button", { name: /^Sửa/ })).toHaveFocus();
  await waitFor(() => expect(total()).toBe("74.000đ"));
});

test("bỏ món từ khung sửa cũng hoàn tác được", async () => {
  const { user, click } = await three();
  await user.click(line(2).getByRole("button", { name: /^Sửa/ }));
  await click("Bỏ khỏi đơn");
  await rest();
  await click("Hoàn tác bỏ Trà đào");
  expect(line(2).getByText("50% đường")).toBeInTheDocument();
});

test("lời hoàn tác tự hết; bỏ hết món thì đơn trống", async () => {
  const { user, add } = await open();
  await add();
  await user.click(line().getByRole("button", { name: /^Bỏ/ }));
  act(() => button(/^Hoàn tác/).blur());
  await act(() => vi.advanceTimersByTimeAsync(9000));
  expect(screen.queryByRole("button", { name: /^Hoàn tác/ })).not.toBeInTheDocument();
  expect(screen.getByText("Bấm món để thêm vào đơn")).toBeInTheDocument();
});

test("sang đơn khác thì không hoàn tác món của đơn trước vào đó", async () => {
  const { user, add, click } = await open();
  await add();
  await add("Trà đá");
  await user.click(line(0).getByRole("button", { name: /^Bỏ/ }));
  await rest();
  await click("Lưu chờ");
  await click("Lưu chờ");
  await add();
  expect(screen.queryByRole("button", { name: /^Hoàn tác/ })).not.toBeInTheDocument();
});

test("bấm đúp Lưu không mở phần thu tiền", async () => {
  const { user, add, click } = await open();
  await add();
  await waitFor(() => expect(collect()).toBeEnabled());
  await user.click(line().getByRole("button", { name: /^Sửa/ }));
  await click("Lưu");
  await user.click(collect());
  expect(screen.queryByRole("heading", { name: /^Thu/ })).not.toBeInTheDocument();
  await rest();
  await user.click(collect());
  expect(screen.getByRole("heading", { name: "Thu 29000" })).toBeInTheDocument();
});
