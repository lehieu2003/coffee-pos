import { UsersIcon } from "@phosphor-icons/react/dist/csr/Users";
import { useQuery } from "@tanstack/react-query";
import { act, screen, waitFor } from "@testing-library/react";
import type { UserEvent } from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useState } from "react";
import { beforeEach, describe, expect, test } from "vitest";
import { Confirm } from "@/shared/ui/Confirm";
import { Primary } from "@/shared/ui/Button";
import { Input } from "@/shared/ui/Input";
import { api, ok } from "@/platform/api";
import type { Screen } from "@/platform/screen";
import { getSession } from "@/platform/session";
import { useUnsaved } from "@/platform/unsaved";
import { FakeHost, staff } from "@/test/host";
import { renderApp } from "@/test/render";
import { at, handle } from "@/test/server";

const lan = staff("lan", ["menu.read"], "Lan");
const minh = staff("minh", ["menu.read"], "Minh");
let host: FakeHost;

function Draft() {
  const [name, setName] = useState("");
  useUnsaved(name !== "" && `Bỏ thay đổi của ${name}?`);
  return <Input label="Tên món" value={name} onChange={setName} />;
}

const show = (component: Screen["component"]): Screen[] => [
  { id: "menu", title: "Menu", order: 1, icon: UsersIcon, component },
];
const drafts = show(Draft);

beforeEach(() => {
  host = FakeHost.current;
  host.accounts = [lan, minh];
});

const username = () => screen.getByLabelText("Tên đăng nhập");
const password = () => screen.getByLabelText("Mật khẩu");

async function signIn(user: UserEvent, name: string, secret = "dung") {
  await user.clear(username());
  await user.type(username(), name);
  await user.clear(password());
  await user.type(password(), secret);
  await user.click(screen.getByRole("button", { name: "Đăng nhập" }));
}

describe("màn đăng nhập", () => {
  test("đăng nhập bằng Enter, từ ô tên sang ô mật khẩu", async () => {
    const { user } = await renderApp(drafts);
    expect(username()).toHaveFocus();
    await user.keyboard("lan{Enter}");
    expect(password()).toHaveFocus();
    expect(host.calls).not.toContain("Session.Login");
    await user.keyboard("dung{Enter}");
    expect(await screen.findByText("Lan")).toBeVisible();
    expect(screen.queryByLabelText("Mật khẩu")).toBeNull();
  });

  test("sai mật khẩu: giữ tên, xóa mật khẩu và đưa con trỏ về đó", async () => {
    const { user } = await renderApp(drafts);
    await signIn(user, "lan", "sai");
    expect(await screen.findByRole("alert")).toHaveTextContent("Tên đăng nhập hoặc mật khẩu không đúng");
    expect(username()).toHaveValue("lan");
    expect(password()).toHaveValue("");
    expect(password()).toHaveFocus();
  });

  test("bị khóa tạm thì hiện câu của server", async () => {
    const message = "Sai quá nhiều lần. Thử lại sau 5 phút.";
    host.override["Session.Login"] = () => ({ state: host.state, error: { code: "too_many_attempts", message } });
    const { user } = await renderApp(drafts);
    await signIn(user, "lan");
    expect(await screen.findByRole("alert")).toHaveTextContent(message);
    expect(password()).toHaveValue("dung");
  });

  test("mất mạng: giữ nội dung đã gõ, và câu lỗi mất khi có mạng lại", async () => {
    const message = "Không kết nối được máy chủ.";
    host.override["Session.Login"] = () => ({ state: host.state, error: { code: "offline", message } });
    const { user } = await renderApp(drafts);
    await act(async () => void host.set({ online: false }));
    expect(screen.getByText("Mất kết nối")).toBeVisible();
    await signIn(user, "lan");
    expect(await screen.findByRole("alert")).toHaveTextContent(message);
    await act(async () => void host.set({ online: true }));
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByText("Mất kết nối")).toBeNull();
    expect(password()).toHaveValue("dung");
  });

  test("phần Go hỏng thì vẫn báo và thử lại được", async () => {
    host.override["Session.Login"] = () => Promise.reject(new Error("hỏng"));
    const { user } = await renderApp(drafts);
    await signIn(user, "lan");
    expect(await screen.findByRole("alert")).toHaveTextContent("Hãy thử lại");
    expect(screen.getByRole("button", { name: "Đăng nhập" })).toBeEnabled();
  });

  test("bỏ trống thì báo từng ô, không gửi", async () => {
    const { user } = await renderApp(drafts);
    await user.click(screen.getByRole("button", { name: "Đăng nhập" }));
    expect(username()).toHaveAccessibleDescription("Nhập tên đăng nhập");
    expect(username()).toBeInvalid();
    expect(password()).toHaveAccessibleDescription("Nhập mật khẩu");
    expect(username()).toHaveFocus();
    expect(host.calls).not.toContain("Session.Login");
    await user.keyboard("l");
    expect(username()).toBeValid();
  });

  test("bấm hai lần chỉ gửi một lần", async () => {
    let release = () => {};
    const held = new Promise<void>((resolve) => (release = resolve));
    host.override["Session.Login"] = async () => {
      await held;
      return { state: host.signIn(lan), error: null };
    };
    const { user } = await renderApp(drafts);
    await signIn(user, "lan");
    expect(screen.getByRole("button", { name: "Đang đăng nhập…" })).toHaveAttribute("aria-disabled", "true");
    await user.click(screen.getByRole("button", { name: "Đang đăng nhập…" }));
    await user.type(password(), "{Enter}");
    release();
    expect(await screen.findByText("Lan")).toBeVisible();
    expect(host.calls.filter((c) => c === "Session.Login")).toHaveLength(1);
  });

  test("hiện và ẩn mật khẩu", async () => {
    const { user } = await renderApp(drafts);
    expect(password()).toHaveAttribute("type", "password");
    await user.click(screen.getByRole("button", { name: "Hiện mật khẩu" }));
    expect(password()).toHaveAttribute("type", "text");
    await user.click(screen.getByRole("button", { name: "Ẩn mật khẩu" }));
    expect(password()).toHaveAttribute("type", "password");
  });

  test("đang mở phiên đã lưu thì chưa hiện form", async () => {
    host.state = { ...host.state, starting: true };
    await renderApp(drafts);
    expect(screen.queryByLabelText("Mật khẩu")).toBeNull();
    await act(async () => void host.signIn(lan));
    expect(await screen.findByText("Lan")).toBeVisible();
  });

  test("báo cho Go khi form có chữ, để phiên đã lưu không mở đè lên", async () => {
    const typing: boolean[] = [];
    host.override["Session.SetTyping"] = (now: never) => void typing.push(now);
    const { user } = await renderApp(drafts);
    await user.type(username(), "mi");
    await user.clear(username());
    await waitFor(() => expect(typing).toEqual([true, false]));
  });

  test("app quá cũ thì không cho đăng nhập", async () => {
    host.state = { ...host.state, required_version: "0.2.0" };
    await renderApp(drafts);
    expect(screen.getByText("Cần cập nhật ứng dụng")).toBeVisible();
    expect(screen.getByText(/0\.2\.0/)).toBeVisible();
    expect(screen.queryByLabelText("Mật khẩu")).toBeNull();
  });

  test("đổi máy chủ", async () => {
    const message = "Địa chỉ máy chủ phải bắt đầu bằng https://";
    const real = host.state;
    host.override["Session.SetServer"] = (address: never) =>
      address === "http://sai"
        ? { state: real, error: { code: "invalid_address", message } }
        : { state: host.set({ server_url: address }), error: null };
    const { user } = await renderApp(drafts);
    await user.click(screen.getByRole("button", { name: "Máy chủ" }));
    const address = screen.getByLabelText("Địa chỉ máy chủ");
    expect(address).toHaveValue("https://pos.example");
    await user.clear(address);
    await user.type(address, "http://sai{Enter}");
    await waitFor(() => expect(address).toHaveAccessibleDescription(message));
    await user.clear(address);
    await user.type(address, "https://moi.example");
    await user.click(screen.getByRole("button", { name: "Lưu" }));
    await waitFor(() => expect(screen.queryByLabelText("Địa chỉ máy chủ")).toBeNull());
    expect(getSession().server_url).toBe("https://moi.example");
  });
});

describe("hết phiên", () => {
  const relogin = () => screen.findByRole("dialog", { name: "Phiên đăng nhập đã hết hạn" });

  test("hộp đăng nhập lại hiện trên màn đang dở, không đóng được bằng Esc, và giữ nội dung", async () => {
    host.signIn(lan);
    const { user } = await renderApp(drafts);
    await user.type(await screen.findByLabelText("Tên món"), "Bạc xỉu");
    await act(async () => host.expire());
    await relogin();
    expect(username()).toHaveValue("lan");
    await waitFor(() => expect(password()).toHaveFocus(), { timeout: 2000 });
    expect(screen.queryByRole("button", { name: "Máy chủ" })).toBeNull();
    await user.keyboard("{Escape}");
    await relogin();
    await user.type(password(), "dung{Enter}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(screen.getByLabelText("Tên món")).toHaveValue("Bạc xỉu");
    expect(screen.getByLabelText("Tên món")).toHaveFocus();
  });

  test("hộp tự hiện lúc đang gõ thì các phím tiếp theo không rơi vào ô nào của hộp", async () => {
    host.signIn(lan);
    const { user } = await renderApp(drafts);
    await user.type(await screen.findByLabelText("Tên món"), "Bạc x");
    await act(async () => host.expire());
    const dialog = await relogin();
    // Người dùng chưa kịp nhìn lên, vẫn gõ nốt rồi sang ô kế tiếp.
    await user.keyboard("ỉu{Tab}35000 ");
    expect(password()).toHaveValue("");
    expect(username()).toHaveValue("lan");
    expect(dialog).toHaveFocus();
    // Ngừng gõ thì ô mật khẩu sẵn sàng.
    await waitFor(() => expect(password()).toHaveFocus(), { timeout: 2000 });
    await user.keyboard("dung{Enter}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(screen.getByLabelText("Tên món")).toHaveValue("Bạc x");
    expect(screen.getByLabelText("Tên món")).toHaveFocus();
  });

  test("vừa Enter để lưu, hoặc không gõ gì, thì ô mật khẩu nhận focus ngay", async () => {
    host.signIn(lan);
    const { user } = await renderApp(drafts);
    await user.type(await screen.findByLabelText("Tên món"), "Trà{Enter}");
    await act(async () => host.expire());
    await relogin();
    expect(password()).toHaveFocus();
  });

  test("app quá cũ mà hộp hiện lúc đang gõ thì phím cách không bấm nhầm Đăng xuất", async () => {
    host.signIn(lan);
    const { user } = await renderApp(drafts);
    await user.type(await screen.findByLabelText("Tên món"), "Bạc");
    await act(async () => void host.set({ required_version: "0.2.0", needs_login: true }));
    await relogin();
    await user.keyboard(" xỉu ");
    expect(getSession().staff).not.toBeNull();
    await user.click(screen.getByRole("button", { name: "Đăng xuất" }));
    await waitFor(() => expect(getSession().staff).toBeNull());
  });

  test("người khác đăng nhập thì màn cũ và dữ liệu cũ bị bỏ", async () => {
    let served = 0;
    handle(http.get(at("/v1/menu"), () => HttpResponse.json({ served: ++served })));
    const { user } = await (async () => {
      host.signIn(lan);
      return renderApp(
        show(() => {
          const menu = useQuery({ queryKey: ["menu"], queryFn: () => ok(api.GET("/v1/menu")) });
          return (
            <>
              <Draft />
              <p>{menu.data ? `Bản ${JSON.stringify(menu.data)}` : "Chưa có dữ liệu"}</p>
            </>
          );
        }),
      );
    })();
    expect(await screen.findByText('Bản {"served":1}')).toBeVisible();
    await user.type(screen.getByLabelText("Tên món"), "Bạc xỉu");
    await act(async () => host.expire());
    await relogin();
    await signIn(user, "minh");
    expect(await screen.findByText("Minh")).toBeVisible();
    expect(screen.getByLabelText("Tên món")).toHaveValue("");
    expect(screen.queryByText('Bản {"served":1}')).toBeNull();
    expect(await screen.findByText('Bản {"served":2}')).toBeVisible();
  });

  test("lưu dở thì tự gửi lại với đúng nội dung, và hộp thoại của màn không đè lên hộp đăng nhập lại", async () => {
    const bodies: string[] = [];
    handle(
      http.post(at("/v1/categories"), async ({ request }) => {
        bodies.push(await request.text());
        return HttpResponse.json({ code: "duplicate_name", message: "Tên đã có" }, { status: 409 });
      }),
    );
    host.signIn(lan);
    const { user } = await renderApp(
      show(() => {
        const [failure, setFailure] = useState("");
        const save = () =>
          ok(api.POST("/v1/categories", { body: { name: "Trà", position: 0, active: true } })).catch((e: Error) =>
            setFailure(e.message),
          );
        return (
          <>
            <Primary label="Lưu" onClick={() => void save()} />
            <Confirm open={failure !== ""} title={failure} action="Tải lại" onConfirm={() => {}} onCancel={() => {}} />
          </>
        );
      }),
    );
    await act(async () => host.expire());
    await relogin();
    // Lưu được bấm ngay trước khi hộp đăng nhập lại hiện ra.
    screen.getByRole("button", { name: "Lưu", hidden: true }).click();
    await user.type(password(), "dung");
    expect(bodies).toEqual([]);
    expect(screen.queryByText("Tên đã có")).toBeNull();
    await user.keyboard("{Enter}");
    expect(await screen.findByRole("alertdialog", { name: "Tên đã có" })).toBeVisible();
    expect(bodies).toEqual(['{"name":"Trà","position":0,"active":true}']);
  });

  test("đăng xuất từ hộp đăng nhập lại, và nói trước là nội dung sẽ mất", async () => {
    host.signIn(lan);
    const { user } = await renderApp(drafts);
    await act(async () => host.expire());
    await relogin();
    expect(screen.queryByText("Đăng xuất sẽ bỏ nội dung chưa lưu.")).toBeNull();
    await act(async () => void host.signIn(lan));
    await user.type(await screen.findByLabelText("Tên món"), "Trà");
    await act(async () => host.expire());
    await relogin();
    expect(screen.getByText("Đăng xuất sẽ bỏ nội dung chưa lưu.")).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Đăng xuất" }));
    expect(await screen.findByRole("heading", { name: "Coffee POS" })).toBeVisible();
    expect(username()).toHaveValue("");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  test("app quá cũ thì vẫn đăng xuất được", async () => {
    host.signIn(lan);
    const { user } = await renderApp(drafts);
    await act(async () => host.expire());
    await act(async () => void host.set({ required_version: "0.2.0" }));
    await relogin();
    expect(screen.queryByLabelText("Mật khẩu")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Đăng xuất" }));
    await waitFor(() => expect(getSession().staff).toBeNull());
  });
});
