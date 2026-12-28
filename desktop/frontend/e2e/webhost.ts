import { spawn } from "node:child_process";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { freePort, root } from "./server";

/** Bật webhost nối đến server ở `server`. Trả về địa chỉ của nó, và hàm tắt nó cùng dữ liệu của các app thử. */
export async function startWebhost(binary: string, server: string) {
  const temporary = await mkdtemp(join(tmpdir(), "coffee-web-"));
  const address = `127.0.0.1:${await freePort()}`;
  const dist = join(root, "desktop/frontend/dist");
  const env = { ...process.env, TMPDIR: temporary, TMP: temporary, TEMP: temporary };
  const webhost = spawn(binary, ["-listen", address, "-server", server, "-dist", dist], { stdio: "inherit", env });
  const stop = async () => {
    webhost.kill();
    await rm(temporary, { recursive: true, force: true });
  };
  const url = `http://${address}`;
  for (let i = 0; i < 100; i++) {
    // oxlint-disable-next-line no-await-in-loop -- Chờ đến khi nó trả lời.
    const up = await fetch(`${url}/licenses.md`).then(
      (r) => r.ok,
      () => false,
    );
    if (up) return { url, stop };
    // oxlint-disable-next-line no-await-in-loop
    await new Promise((wait) => setTimeout(wait, 100));
  }
  await stop();
  throw new Error("webhost không trả lời; đã chạy make build-frontend chưa?");
}
