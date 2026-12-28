import { screen, waitFor } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import { FakeHost } from "@/test/host";
import { failure, offline } from "@/test/server";
import { ShiftServer } from "@/test/shift-server";
import { busyServer, countFirst, enterTotal, show } from "./testing";

const day = 24 * 60 * 60 * 1000;

test("mất trả lời khi chốt rồi mở lại app: gửi lại cùng khóa và thấy kết quả", async () => {
  const server = busyServer();
  const before = await show({ server });
  await countFirst(before, "640.000");
  server.loseAnswer("closeShift");
  await before.click("Chốt ca");
  await before.confirm("Chốt ca");
  expect(await screen.findByText(/Chưa rõ đã chốt ca hay chưa/)).toBeVisible();
  before.quit();

  const after = await show({ server });
  expect(await screen.findByText(/Chưa rõ đã chốt ca hay chưa/)).toBeVisible();
  // Không tự gửi, và không mời mở ca mới khi chưa biết ca cũ ra sao.
  expect(server.of("closeShift")).toHaveLength(1);
  expect(screen.queryByRole("button", { name: "Mở ca" })).not.toBeInTheDocument();
  await after.click("Gửi lại");
  expect(await screen.findByRole("heading", { name: "Đã chốt ca" })).toBeVisible();
  const [first, second] = server.of("closeShift");
  expect(second).toEqual(first);
});

test("khóa và đúng nội dung đã nằm trên đĩa trước khi gửi", async () => {
  const server = new ShiftServer();
  const release = server.hold("openShift");
  const { fill, click, host } = await show({ server });
  await fill("Tiền đầu ca", "500.000");
  await click("Mở ca");
  await waitFor(() => expect(server.of("openShift")).toHaveLength(1));
  const saved = [...host.files.values()].join();
  const [sent] = server.of("openShift");
  expect(saved).toContain(sent?.key);
  expect(saved).toContain(JSON.stringify(sent?.text));
  release();
  expect(await screen.findByText("Đang bán")).toBeVisible();
  await waitFor(() => expect([...host.files.values()].join()).not.toContain(sent?.key));
});

test("không ghi được đĩa thì không gửi, và nói đúng như vậy", async () => {
  const { server, fill, click, host } = await show();
  await fill("Tiền đầu ca", "500.000");
  host.override["Files.Save"] = () => Promise.reject(new Error("đầy đĩa"));
  await click("Mở ca");
  expect(await screen.findByText(/nên chưa gửi gì/)).toBeVisible();
  expect(server.writes).toEqual([]);
  expect(screen.queryByText(/Chưa rõ/)).not.toBeInTheDocument();
});

test("mất trả lời khoản chi: gửi lại không ghi hai lần", async () => {
  const server = busyServer();
  const { click, fill } = await show({ server });
  server.loseAnswer("addCashMovement");
  await click("Chi khác");
  await fill("Số tiền", "45.000");
  await fill("Lý do", "Mua đường");
  await click("Ghi khoản chi");
  expect(await screen.findByText(/Chưa rõ khoản chi 45\.000đ đã được ghi hay chưa/)).toBeVisible();
  // Trong lúc chưa rõ thì không làm việc ghi khác.
  for (const name of ["Thu khác", "Chi khác", "Đếm két"]) {
    expect(screen.queryByRole("button", { name })).not.toBeInTheDocument();
  }
  await click("Gửi lại");
  await waitFor(() => expect(screen.queryByText(/Chưa rõ/)).not.toBeInTheDocument());
  expect(server.current?.movements).toHaveLength(3);
});

test("503 lúc đếm: nói vì sao, cho gửi lại, và cùng một khóa", async () => {
  const server = busyServer();
  const view = await show({ server });
  server.fail("countShift", () => failure(503, "unavailable", "Máy chủ đang bận"));
  await countFirst(view, "640.000");
  expect(await screen.findByText(/các máy khác đang bán/)).toBeVisible();
  await view.click("Gửi lại");
  await waitFor(() => expect(server.of("countShift")).toHaveLength(2));
  server.fail("countShift", null);
  await view.click("Gửi lại");
  expect(await screen.findAllByText("Khớp")).not.toHaveLength(0);
  expect(new Set(server.of("countShift").map((w) => w.key + w.text)).size).toBe(1);
  expect(server.current?.counts).toHaveLength(1);
});

test("gửi lại mà bị từ chối chắc chắn thì trở về bước đếm với số đã nhập", async () => {
  const server = busyServer();
  const view = await show({ server });
  server.fail("countShift", offline);
  await countFirst(view, "615.000");
  await screen.findByRole("button", { name: "Gửi lại" });
  server.fail("countShift", () => failure(409, "shift_has_pending_orders", "Còn đơn chờ thanh toán"));
  await view.click("Gửi lại");
  expect(await screen.findByText("Còn đơn chờ thanh toán")).toBeVisible();
  expect(screen.getByRole("textbox", { name: "Tổng tiền trong két" })).toHaveValue("615.000");
});

test("người khác đăng nhập máy này không thấy và không gửi được khóa của Lan", async () => {
  const server = busyServer();
  const lan = await show({ server });
  server.loseAnswer("countShift");
  await countFirst(lan, "640.000");
  await screen.findByText(/Chưa rõ lần đếm/);
  lan.quit();
  const hoa = await show({ server, username: "hoa" });
  expect(await screen.findByText("Đang đếm két")).toBeVisible();
  expect(screen.queryByText(/Chưa rõ/)).not.toBeInTheDocument();
  hoa.quit();
  await show({ server });
  expect(await screen.findByText(/Chưa rõ lần đếm/)).toBeVisible();
});

test("máy chủ khác thì không thấy khóa của máy chủ này", async () => {
  const server = busyServer();
  const lan = await show({ server });
  server.loseAnswer("countShift");
  await countFirst(lan, "640.000");
  await screen.findByText(/Chưa rõ lần đếm/);
  lan.quit();
  FakeHost.current.set({ server_url: "https://khac.example" });
  await show({ server });
  expect(await screen.findByText("Đang đếm két")).toBeVisible();
  expect(screen.queryByText(/Chưa rõ/)).not.toBeInTheDocument();
});

test("khóa quá 6 ngày thì không gửi lại được, chỉ xem lại rồi bỏ", async () => {
  const server = busyServer();
  const before = await show({ server });
  server.loseAnswer("countShift");
  await countFirst(before, "640.000");
  await screen.findByText(/Chưa rõ lần đếm/);
  before.quit();
  vi.spyOn(Date, "now").mockReturnValue(Date.now() + 6 * day);
  try {
    const after = await show({ server });
    expect(await screen.findByText(/đã quá lâu nên không gửi lại được/)).toBeVisible();
    expect(screen.queryByRole("button", { name: "Gửi lại" })).not.toBeInTheDocument();
    await after.click("Bỏ lần gửi này");
    await after.confirm("Bỏ lần gửi này");
    expect(await screen.findByRole("button", { name: "Đếm lại" })).toBeVisible();
    expect(server.of("countShift")).toHaveLength(1);
  } finally {
    vi.restoreAllMocks();
  }
});

test("gửi lại mà server vẫn báo lỗi khác thì mới có lối bỏ", async () => {
  const server = busyServer();
  const view = await show({ server });
  server.fail("countShift", offline);
  await countFirst(view, "640.000");
  await view.click("Gửi lại");
  await waitFor(() => expect(server.of("countShift")).toHaveLength(2));
  expect(screen.queryByRole("button", { name: "Bỏ lần gửi này" })).not.toBeInTheDocument();
  server.fail("countShift", () => failure(409, "idempotency_conflict", "Khóa đã dùng cho nội dung khác"));
  await view.click("Gửi lại");
  expect(await screen.findByRole("button", { name: "Bỏ lần gửi này" })).toBeVisible();
});

test("tắt app khi đang đếm thì mở lại đúng chỗ, số còn nguyên ở cả hai cách đếm", async () => {
  const server = busyServer();
  const before = await show({ server });
  await enterTotal(before, "615.000");
  await before.openTab("Theo mệnh giá");
  await before.fill("200.000đ", "3");
  await waitFor(() => expect([...before.host.files.values()].join()).toContain('"200000":"3"'));
  before.quit();
  const after = await show({ server });
  expect(await screen.findByRole("textbox", { name: "200.000đ" })).toHaveValue("3");
  await after.openTab("Nhập tổng");
  expect(screen.getByRole("textbox", { name: "Tổng tiền trong két" })).toHaveValue("615.000");
});

test("quay lại rồi đếm tiếp thì số còn đó, và xóa được", async () => {
  const view = await show({ server: busyServer() });
  await enterTotal(view, "615.000");
  await view.click("Quay lại");
  expect(await screen.findByText("Đang bán")).toBeVisible();
  expect(screen.getByRole("button", { name: "Đếm két" })).toHaveFocus();
  await view.click("Đếm két");
  expect(screen.getByRole("textbox", { name: "Tổng tiền trong két" })).toHaveValue("615.000");
  await view.click("Xóa số đã nhập");
  expect(screen.getByRole("textbox", { name: "Tổng tiền trong két" })).toHaveValue("");
});

test("ghi chú đang viết còn nguyên khi mở lại app", async () => {
  const server = busyServer();
  const before = await show({ server });
  await countFirst(before, "620.000");
  await before.fill("Ghi chú", "Trả nhầm");
  await waitFor(() => expect([...before.host.files.values()].join()).toContain("Trả nhầm"));
  before.quit();
  await show({ server });
  expect(await screen.findByRole("textbox", { name: "Ghi chú" })).toHaveValue("Trả nhầm");
});

test("file trên máy bị hỏng: giữ bản hỏng, báo người dùng, và vẫn dùng được", async () => {
  FakeHost.current.files.set("shift", "{hỏng");
  const { host } = await show({ server: busyServer() });
  expect(await screen.findByText(/Dữ liệu của ca trên máy này bị hỏng/)).toBeVisible();
  expect([...host.files].some(([name, text]) => name.startsWith("shift.broken-") && text.includes("hỏng"))).toBe(true);
  expect(await screen.findByRole("button", { name: "Đếm két" })).toBeVisible();
});

test("không đọc được file thì không cho ghi gì, đến khi đọc lại được", async () => {
  const host = FakeHost.current;
  host.override["Files.Load"] = () => Promise.reject(new Error("lỗi đĩa"));
  const { click } = await show({ server: busyServer() });
  expect(await screen.findByText(/Không đọc được dữ liệu của ca trên máy này/)).toBeVisible();
  expect(screen.queryByRole("button", { name: "Đếm két" })).not.toBeInTheDocument();
  delete host.override["Files.Load"];
  await click("Thử lại");
  expect(await screen.findByRole("button", { name: "Đếm két" })).toBeVisible();
});
