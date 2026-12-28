import { login, setTyping, useSession } from "@/platform/session";

/** Điều mà hai ô đăng nhập cần từ phiên. */
export function useLogin() {
  const { online, required_version } = useSession();
  return { online, requiredVersion: required_version, login, setTyping };
}

export type LoginData = ReturnType<typeof useLogin>;
