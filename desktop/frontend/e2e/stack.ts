import { execFile, spawn } from "node:child_process";
import { randomUUID } from "node:crypto";
import { mkdtemp, rm } from "node:fs/promises";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { delimiter, join, resolve } from "node:path";

/** Mật khẩu của mọi tài khoản thử. */
export const password = "mat-khau-dai";

const root = resolve(import.meta.dirname, "../../..");

/** Chạy một lệnh đến khi xong và trả về những gì nó in ra. */
function run(command: string, args: string[], options: { input?: string; cwd?: string } = {}): Promise<string> {
  return new Promise((done, fail) => {
    const child = execFile(
      command,
      args,
      { cwd: options.cwd, timeout: 5 * 60_000, maxBuffer: 64 << 20 },
      (error, stdout, stderr) => {
        if (error) fail(new Error(`${command} ${args.join(" ")}: ${error.message}\n${stdout}${stderr}`));
        else done(stdout);
      },
    );
    child.stdin?.end(options.input ?? "");
  });
}

const compose = (args: string[], input?: string) => run("docker", ["compose", ...args], { input });

/** Tạo một quản lý bằng lệnh trong docs/runbooks/deploy.md. */
export async function createManager(username: string, name: string): Promise<void> {
  const args = ["exec", "-T", "server", "/coffee-server", "create-manager"];
  await compose([...args, "--username", username, "--display-name", name], `${password}\n`);
}

/** Chạy một câu SQL, để tạo tình huống mà app không tự tạo được, như phiên hết hạn. */
export async function sql(query: string): Promise<string> {
  const psql = ["psql", "-U", "coffee", "-X", "-A", "-t", "-v", "ON_ERROR_STOP=1", "-c", query];
  return (await compose(["exec", "-T", "postgres", ...psql])).trim();
}

/** Một cổng trống trên máy này. */
function freePort(): Promise<number> {
  return new Promise((done, fail) => {
    const probe = createServer();
    probe.once("error", fail);
    probe.listen(0, "127.0.0.1", () => {
      const address = probe.address();
      probe.close(() =>
        address && typeof address === "object" ? done(address.port) : fail(new Error("không có cổng")),
      );
    });
  });
}

/**
 * Bật một bộ server riêng, dựng từ server/Dockerfile và deploy/ như make local-up, rồi bật webhost nối đến nó. Trả về hàm
 * xóa mọi container, volume, mạng, image và file mà nó đã tạo.
 */
export default async function setup(): Promise<() => Promise<void>> {
  const project = `coffee-pos-web-${randomUUID().slice(0, 8)}`;
  const image = `coffee-pos-server:${project}`;
  const deploy = join(root, "deploy");
  const port = await freePort();
  Object.assign(process.env, {
    COMPOSE_PROJECT_NAME: project,
    COMPOSE_FILE: [join(deploy, "compose.yaml"), join(deploy, "compose.local.yaml")].join(delimiter),
    COMPOSE_PATH_SEPARATOR: delimiter,
    COMPOSE_PROFILES: "",
    SERVER_IMAGE: image,
    SITE_ADDRESS: ":80",
    POSTGRES_PASSWORD: "e2e",
    VERSION: "e2e",
    MIN_DESKTOP_VERSION: "",
    LOG_LEVEL: "",
    LOCAL_PORT: String(port),
  });

  const temporary = await mkdtemp(join(tmpdir(), "coffee-web-"));
  const binary = join(temporary, process.platform === "win32" ? "webhost.exe" : "webhost");
  let webhost: ReturnType<typeof spawn> | undefined;
  const teardown = async () => {
    webhost?.kill();
    await compose(["down", "--volumes", "--remove-orphans"]);
    await run("docker", ["image", "rm", image]);
    await rm(temporary, { recursive: true, force: true });
  };

  try {
    await Promise.all([
      compose(["build", "--quiet"]).then(() => compose(["up", "-d", "--wait"])),
      run("go", ["build", "-o", binary, "./internal/webhost"], { cwd: join(root, "desktop") }),
    ]);
    const address = `127.0.0.1:${await freePort()}`;
    const dist = join(root, "desktop/frontend/dist");
    // TMPDIR riêng, để dữ liệu của app thử bị xóa cùng thư mục tạm.
    const env = { ...process.env, TMPDIR: temporary, TMP: temporary, TEMP: temporary };
    webhost = spawn(binary, ["-listen", address, "-server", `http://127.0.0.1:${port}`, "-dist", dist], {
      stdio: "inherit",
      env,
    });
    process.env.WEBHOST_URL = `http://${address}`;
    for (let i = 0; ; i++) {
      const up = await fetch(`http://${address}/licenses.md`).then(
        (r) => r.ok,
        () => false,
      );
      if (up) break;
      if (i === 100) throw new Error("webhost không trả lời; đã chạy make build-frontend chưa?");
      await new Promise((wait) => setTimeout(wait, 100));
    }
  } catch (error) {
    await teardown().catch(() => {});
    throw error;
  }
  return teardown;
}
