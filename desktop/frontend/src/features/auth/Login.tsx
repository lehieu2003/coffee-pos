import { useRef } from "react";
import { setServer, useSession } from "@/platform/session";
import { Loading } from "@/shared/ui/Loading";
import { useLogin } from "./api";
import { Credentials } from "./components/Credentials";
import { Server } from "./components/Server";

/** Màn đăng nhập. */
export function Login() {
  const { starting, server_url } = useSession();
  const data = useLogin();
  const passwordInput = useRef<HTMLInputElement>(null);
  return (
    <main className="flex h-full justify-center overflow-y-auto bg-surface p-24">
      {starting ? (
        <Loading />
      ) : (
        <div className="my-auto flex w-card flex-col gap-16 rounded-card border border-line bg-page p-32">
          <h1 className="text-title font-bold">Coffee POS</h1>
          <Credentials username="" passwordInput={passwordInput} data={data} />
          <Server key={server_url} address={server_url} onSave={setServer} />
        </div>
      )}
    </main>
  );
}
