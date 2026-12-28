import { useMemo, useSyncExternalStore } from "react";
import { events, Session, type Problem, type State } from "@/generated/mygo";
import type { components } from "@/generated/api";

export type { Problem };

type Permission = components["schemas"]["Permission"];

export interface SessionState extends State {
  /** Một việc ghi vừa bị từ chối vì người dùng không còn quyền, và người dùng chưa đọc lời báo. */
  refused: boolean;
}

const initial: SessionState = {
  seq: 0,
  server_url: "",
  version: "",
  starting: true,
  staff: null,
  visit: 0,
  needs_login: false,
  online: true,
  required_version: "",
  refused: false,
};

let state = initial;
let stop = () => {};
const listeners = new Set<() => void>();

function replace(next: SessionState): void {
  state = next;
  for (const listener of [...listeners]) listener();
}

/** Nhận trạng thái từ Go. Sự kiện và câu trả lời có thể đến không đúng thứ tự, nên bản cũ bị bỏ. */
function apply(next: State): void {
  if (next.seq <= state.seq) return;
  replace({ ...next, refused: state.refused && next.visit === state.visit });
}

/** Bắt đầu nghe trạng thái từ Go. Gọi một lần, trước khi dựng app. */
export async function startSession(): Promise<void> {
  stop();
  stop = events.session.on(apply);
  await syncSession();
}

export function getSession(): SessionState {
  return state;
}

export function subscribeSession(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/** Hỏi Go trạng thái hiện tại, khi sự kiện báo nó đổi có thể chưa đến. */
export async function syncSession(): Promise<void> {
  apply(await Session.state());
}

/** Đọc lại quyền của người đang dùng từ server. */
export async function refreshSession(): Promise<void> {
  apply(await Session.refresh());
}

/** Đăng nhập. Trả về lỗi để hiện, hoặc null khi xong. */
export async function login(username: string, password: string): Promise<Problem | null> {
  const result = await Session.login(username, password);
  apply(result.state);
  return result.error;
}

export async function logout(): Promise<void> {
  apply(await Session.logout());
}

/** Báo cho Go là người dùng đang gõ ở form đăng nhập, để phiên đã lưu không mở đè lên. */
export async function setTyping(typing: boolean): Promise<void> {
  await Session.setTyping(typing);
}

/** Đổi máy chủ và bỏ phiên với máy chủ cũ. Trả về lỗi để hiện, hoặc null khi xong. */
export async function setServer(address: string): Promise<Problem | null> {
  const result = await Session.setServer(address);
  apply(result.state);
  return result.error;
}

export function setRefused(refused: boolean): void {
  if (state.refused !== refused) replace({ ...state, refused });
}

/** Cho biết người đang dùng có quyền này không. Không nêu quyền thì ai cũng được. */
export function can(permission: Permission | undefined): boolean {
  return allows(state, permission);
}

function allows(from: SessionState, permission: Permission | undefined): boolean {
  return permission === undefined || (from.staff?.permissions.includes(permission) ?? false);
}

/** Trạng thái phiên, kèm `can` theo quyền hiện tại. */
export function useSession(): SessionState & { can: typeof can } {
  const current = useSyncExternalStore(subscribeSession, getSession);
  return useMemo(() => ({ ...current, can: (permission) => allows(current, permission) }), [current]);
}

/** Chỉ dành cho test. */
export function resetSession(): void {
  stop();
  stop = () => {};
  listeners.clear();
  state = initial;
}
