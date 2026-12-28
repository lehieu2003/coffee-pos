import { ForkKnifeIcon } from "@phosphor-icons/react/dist/csr/ForkKnife";
import { UsersIcon } from "@phosphor-icons/react/dist/csr/Users";
import { useQuery } from "@tanstack/react-query";
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { http } from "msw";
import { useState } from "react";
import { beforeEach, describe, expect, test, vi } from "vitest";
import { Input } from "@/shared/ui/Input";
import { Primary } from "@/shared/ui/Button";
import { api, ok } from "@/platform/api";
import type { Screen } from "@/platform/screen";
import { useUnsaved } from "@/platform/unsaved";
import { FakeHost, staff } from "@/test/host";
import { renderApp } from "@/test/render";
import { at, failure, handle } from "@/test/server";

const lan = staff("lan", ["menu.read", "staff.manage"], "Lan");
let host: FakeHost;

const menu: Screen = {
  id: "menu",
  title: "Menu",
  permission: "menu.read",
  order: 1,
  icon: ForkKnifeIcon,
  component: () => <h1>Danh sách món</h1>,
};
const people: Screen = {
  id: "staff",
  title: "Nhân viên",
  permission: "staff.manage",
  order: 2,
  icon: UsersIcon,
  component: () => <h1>Danh sách nhân viên</h1>,
};

function Form() {
  const [name, setName] = useState("");
  const [open, setOpen] = useState(true);
  const leave = useUnsaved(open && name !== "" && `Bỏ thay đổi của ${name}?`);
  return (
    <>
      <h1>Danh sách món</h1>
      {open && <Input label="Tên món" value={name} onChange={setName} />}
      <button onClick={() => setName("")}>Đã lưu</button>
      <button onClick={() => leave(() => setOpen(false))}>Đóng form</button>
    </>
  );
}

beforeEach(() => {
  host = FakeHost.current;
  host.accounts = [lan];
  host.signIn(lan);
});

const nav = () => within(screen.getByRole("navigation", { name: "Màn hình" }));
const go = (name: string) => nav().getByRole("button", { name });

describe("điều hướng", () => {
  test("màn đầu tiên mở sẵn, bấm để đổi màn, và báo mục đang chọn", async () => {
    const { user } = await renderApp([people, menu]);
    expect(await screen.findByText("Danh sách món")).toBeVisible();
    expect(go("Menu")).toHaveAttribute("aria-current", "page");
    await user.click(go("Nhân viên"));
    expect(await screen.findByText("Danh sách nhân viên")).toBeVisible();
    expect(screen.queryByText("Danh sách món")).toBeNull();
    expect(go("Nhân viên")).toHaveAttribute("aria-current", "page");
    expect(go("Menu")).not.toHaveAttribute("aria-current");
    expect(nav().queryByRole("button", { name: "Đăng xuất" })).toBeNull();
  });

  test("bấm chuột vào mục nào thì mục đó có focus, kể cả trong WebKit", async () => {
    await renderApp([menu, people]);
    // WebKit không tự đưa focus vào nút; fireEvent cũng vậy.
    fireEvent.click(go("Nhân viên"), { detail: 1 });
    expect(go("Nhân viên")).toHaveFocus();
    expect(await screen.findByText("Danh sách nhân viên")).toBeVisible();
  });

  test("chỉ thấy màn được dùng", async () => {
    host.signIn({ ...lan, permissions: ["menu.read"] });
    await renderApp([menu, people]);
    expect(go("Menu")).toBeVisible();
    expect(nav().queryByRole("button", { name: "Nhân viên" })).toBeNull();
  });

  test("tài khoản chưa có màn nào vẫn đăng xuất được", async () => {
    const { user } = await renderApp([]);
    expect(screen.getByText("Tài khoản này chưa có màn hình nào")).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Đăng xuất" }));
    expect(await screen.findByLabelText("Tên đăng nhập")).toBeVisible();
  });

  test("rời màn thì yêu cầu đang chờ bị hủy", async () => {
    let aborted = false;
    handle(
      http.get(at("/v1/menu"), ({ request }) => {
        request.signal.addEventListener("abort", () => (aborted = true));
        return new Promise<never>(() => {});
      }),
    );
    const loading: Screen = {
      ...menu,
      component: function Menu() {
        useQuery({ queryKey: ["menu"], queryFn: ({ signal }) => ok(api.GET("/v1/menu", { signal })) });
        return <h1>Danh sách món</h1>;
      },
    };
    const { user } = await renderApp([loading, people]);
    await screen.findByText("Danh sách món");
    await user.click(go("Nhân viên"));
    await waitFor(() => expect(aborted).toBe(true));
  });

  test("màn bị lỗi không làm trắng app", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    let broken = true;
    const crash: Screen = {
      ...menu,
      component: () => {
        if (broken) throw new Error("hỏng");
        return <h1>Danh sách món</h1>;
      },
    };
    const { user } = await renderApp([crash, people]);
    expect(await screen.findByRole("alert")).toHaveTextContent("Màn hình này gặp lỗi");
    broken = false;
    await user.click(screen.getByRole("button", { name: "Mở lại" }));
    expect(await screen.findByText("Danh sách món")).toBeVisible();
  });
});

describe("mất quyền", () => {
  const said = "Bạn không còn quyền dùng màn Nhân viên, nên màn đó đã đóng.";

  test("màn đang mở đóng lại và nói vì sao, kể cả khi có nội dung chưa lưu", async () => {
    const editing = { ...people, component: Form };
    const { user } = await renderApp([menu, editing]);
    await user.click(go("Nhân viên"));
    await user.type(await screen.findByLabelText("Tên món"), "Trà");
    await act(async () => void host.signIn({ ...lan, permissions: ["menu.read"] }));
    expect(await screen.findByText(said)).toBeVisible();
    expect(await screen.findByText("Danh sách món")).toBeVisible();
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(nav().queryByRole("button", { name: "Nhân viên" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Đóng" }));
    expect(screen.queryByText(said)).toBeNull();
  });

  const lose = () => act(async () => void host.signIn({ ...lan, permissions: ["menu.read"] }));

  test.each([
    ["trong màn", () => screen.findByLabelText("Tên món")],
    ["ở mục của màn", async () => go("Nhân viên")],
  ])("focus đang %s thì chuyển vào màn vừa mở", async (_, target) => {
    const { user } = await renderApp([menu, { ...people, component: Form }]);
    await user.click(go("Nhân viên"));
    await user.click(await target());
    await lose();
    expect(await screen.findByText("Danh sách món")).toBeVisible();
    await waitFor(() => expect(screen.getByRole("main")).toHaveFocus());
  });

  test("focus đang ở hộp hỏi thì cũng chuyển vào màn vừa mở", async () => {
    const { user } = await renderApp([menu, { ...people, component: Form }]);
    await user.click(go("Nhân viên"));
    await user.type(await screen.findByLabelText("Tên món"), "Trà");
    await waitFor(() => expect(host.unsaved).toBe(true));
    await act(async () => void host.close());
    await screen.findByRole("alertdialog");
    await lose();
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    // Hộp trả focus sau khi đóng.
    await act(async () => void (await new Promise((next) => setTimeout(next, 30))));
    expect(screen.getByRole("main")).toHaveFocus();
  });

  test("không lấy focus của phần vẫn còn", async () => {
    const { user } = await renderApp([menu, { ...people, component: Form }]);
    await user.click(go("Nhân viên"));
    await screen.findByLabelText("Tên món");
    act(() => screen.getByRole("button", { name: "Đăng xuất" }).focus());
    await lose();
    expect(await screen.findByText("Danh sách món")).toBeVisible();
    expect(screen.getByRole("button", { name: "Đăng xuất" })).toHaveFocus();
  });

  test("việc ghi bị từ chối được báo dù màn của nó đã đóng", async () => {
    handle(http.post(at("/v1/categories"), () => failure(403, "forbidden")));
    const save = () =>
      ok(api.POST("/v1/categories", { body: { name: "Trà", position: 0, active: true } })).catch(() => {});
    const sending = { ...people, component: () => <Primary label="Gửi" onClick={() => void save()} /> };
    const { user } = await renderApp([menu, sending]);
    await user.click(go("Nhân viên"));
    host.accounts = [{ ...lan, permissions: ["menu.read"] }];
    await user.click(await screen.findByRole("button", { name: "Gửi" }));
    const refused = "Bạn không còn quyền làm việc vừa gửi, nên việc đó chưa được thực hiện.";
    expect(await screen.findByText(refused)).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Đóng" }));
    expect(screen.queryByText(refused)).toBeNull();
    expect(screen.queryByText(said)).toBeNull();
  });

  test("đổi quyền khác không dựng lại màn đang mở", async () => {
    const { user } = await renderApp([{ ...menu, component: Form }, people]);
    await user.type(await screen.findByLabelText("Tên món"), "Trà");
    await act(async () => void host.signIn({ ...lan, permissions: ["menu.read"] }));
    expect(screen.getByLabelText("Tên món")).toHaveValue("Trà");
  });
});

describe("tình trạng app", () => {
  test("kết nối, người dùng và vai trò", async () => {
    host.signIn({ ...lan, roles: ["cashier", "server"] });
    await renderApp([menu]);
    expect(screen.getByText("Đã kết nối")).toBeVisible();
    expect(screen.getByText("Lan")).toHaveAttribute("title", "Lan");
    expect(screen.getByText("Thu ngân, Giao đồ")).toBeVisible();
    await act(async () => void host.set({ online: false }));
    expect(screen.getByText("Mất kết nối")).toBeVisible();
    expect(screen.queryByText("Đã kết nối")).toBeNull();
  });

  test("có mạng lại thì đọc lại dữ liệu", async () => {
    let reads = 0;
    handle(
      http.get(at("/v1/menu"), () => {
        reads++;
        return failure(503, "unavailable");
      }),
    );
    const loading: Screen = {
      ...menu,
      component: function Menu() {
        useQuery({ queryKey: ["menu"], queryFn: () => ok(api.GET("/v1/menu")) });
        return <h1>Danh sách món</h1>;
      },
    };
    await renderApp([loading]);
    await waitFor(() => expect(reads).toBe(1));
    await act(async () => void host.set({ online: false }));
    await act(async () => void host.set({ online: true }));
    await waitFor(() => expect(reads).toBe(2));
  });

  test("cần cập nhật thì báo nhưng không đóng màn đang dùng", async () => {
    await renderApp([menu]);
    await act(async () => void host.set({ required_version: "0.2.0" }));
    expect(screen.getByText("Cần cập nhật ứng dụng")).toBeVisible();
    expect(await screen.findByText("Danh sách món")).toBeVisible();
  });
});

describe("nội dung chưa lưu", () => {
  const form: Screen = { ...menu, component: Form };
  const question = "Bỏ thay đổi của Trà?";

  async function typed() {
    const app = await renderApp([form, people]);
    await app.user.type(await screen.findByLabelText("Tên món"), "Trà");
    await waitFor(() => expect(host.unsaved).toBe(true));
    return app;
  }

  test.each([
    ["đổi màn", () => go("Nhân viên"), () => screen.findByText("Danh sách nhân viên")],
    ["đăng xuất", () => screen.getByRole("button", { name: "Đăng xuất" }), () => screen.findByLabelText("Mật khẩu")],
    [
      "đóng form",
      () => screen.getByRole("button", { name: "Đóng form" }),
      () => waitFor(() => expect(screen.queryByLabelText("Tên món")).toBeNull()),
    ],
  ])("hỏi khi %s", async (_, button, left) => {
    const { user } = await typed();
    await user.click(go("Menu"));
    expect(screen.queryByRole("alertdialog")).toBeNull();

    await user.click(button());
    expect(await screen.findByRole("alertdialog", { name: question })).toHaveAccessibleDescription(
      "Nội dung chưa lưu sẽ mất.",
    );
    expect(screen.getByRole("button", { name: "Hủy" })).toHaveFocus();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(screen.getByLabelText("Tên món")).toHaveValue("Trà");

    await user.click(button());
    await user.click(await screen.findByRole("button", { name: "Bỏ thay đổi" }));
    await left();
  });

  test("hỏi khi đóng cửa sổ", async () => {
    const { user } = await typed();
    await act(async () => void expect(host.close()).toBe(false));
    await user.click(await screen.findByRole("button", { name: "Hủy" }));
    expect(host.left).toBe(0);
    await act(async () => void host.close());
    await user.click(await screen.findByRole("button", { name: "Bỏ thay đổi" }));
    await waitFor(() => expect(host.left).toBe(1));
  });

  test("hết phiên thì đóng cửa sổ ngay, không hỏi đè lên hộp đăng nhập lại", async () => {
    await typed();
    await act(async () => host.expire());
    await act(async () => void host.close());
    await waitFor(() => expect(host.left).toBe(1));
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  test("lưu xong trong lúc đang hỏi thì hộp tự đóng và người dùng ở lại", async () => {
    const { user } = await typed();
    await user.click(go("Nhân viên"));
    await screen.findByRole("alertdialog");
    await act(async () => screen.getByText("Đã lưu").click());
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(screen.getByText("Danh sách món")).toBeVisible();
    await waitFor(() => expect(host.unsaved).toBe(false));
    expect(host.close()).toBe(true);
  });
});
