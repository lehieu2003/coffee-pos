import { act, renderHook } from "@testing-library/react";
import { expect, test } from "vitest";
import { FakeHost, staff } from "@/test/host";
import { getSession, startSession, useSession } from "./session";

test("bỏ trạng thái cũ đến muộn", async () => {
  const host = FakeHost.current;
  await startSession();
  const old = host.set({ online: false });
  host.set({ online: true });
  host.emit("session", old);
  expect(getSession().online).toBe(true);
});

test("sự kiện đến trước câu trả lời đầu tiên vẫn được giữ", async () => {
  const host = FakeHost.current;
  const first = host.state;
  host.override["Session.State"] = async () => first;
  const started = startSession();
  host.signIn(staff("lan"));
  await started;
  expect(getSession().staff?.username).toBe("lan");
});

test("can đổi theo quyền của người đang dùng", async () => {
  const host = FakeHost.current;
  await startSession();
  const { result } = renderHook(() => useSession());
  expect(result.current.can("menu.read")).toBe(false);
  expect(result.current.can(undefined)).toBe(true);
  act(() => void host.signIn(staff("lan", ["menu.read"])));
  expect(result.current.can("menu.read")).toBe(true);
  expect(result.current.can("staff.manage")).toBe(false);
});
