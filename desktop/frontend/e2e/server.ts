import { execFile } from "node:child_process";
import { randomInt, randomUUID } from "node:crypto";
import { createServer } from "node:net";
import { delimiter, join, resolve } from "node:path";

/** Mật khẩu của mọi tài khoản thử dùng chung server. */
export const password = "mat-khau-dai";

export const root = resolve(import.meta.dirname, "../../..");

interface RunOptions {
  input?: string;
  cwd?: string;
  env?: NodeJS.ProcessEnv;
}

/** Chạy một lệnh đến khi xong và trả về những gì nó in ra. */
export function run(command: string, args: string[], { input, cwd, env }: RunOptions = {}): Promise<string> {
  return new Promise((done, fail) => {
    const child = execFile(
      command,
      args,
      { cwd, env: { ...process.env, ...env }, timeout: 5 * 60_000, maxBuffer: 64 << 20 },
      (error, stdout, stderr) => {
        if (error) fail(new Error(`${command} ${args.join(" ")}: ${error.message}\n${stdout}${stderr}`));
        else done(stdout);
      },
    );
    child.stdin?.end(input ?? "");
  });
}

const isFree = (port: number) =>
  new Promise<boolean>((done) => {
    const probe = createServer();
    probe.once("error", () => done(false));
    probe.listen(port, "127.0.0.1", () => probe.close(() => done(true)));
  });

/** Một cổng trống dưới dải mà hệ điều hành tự cấp, để không ai được cấp cổng đó trong lúc server tắt. */
export async function freePort(): Promise<number> {
  for (let i = 0; i < 100; i++) {
    const port = randomInt(20_000, 30_000);
    // oxlint-disable-next-line no-await-in-loop -- Thử từng cổng.
    if (await isFree(port)) return port;
  }
  throw new Error("không tìm được cổng trống");
}

/** Tên và cổng của một bộ server, đủ để process khác dùng lại nó. */
interface Place {
  project: string;
  image: string;
  port: number;
}

/** Một bộ server riêng của test, dựng từ server/Dockerfile và các file trong deploy/ như make local-up. */
export class Server {
  private constructor(readonly place: Place) {}

  /** Bật một server mới. Image được build khi chưa có. */
  static async start(project: string, image: string): Promise<Server> {
    const server = new Server({ project, image, port: await freePort() });
    try {
      await server.up();
    } catch (error) {
      await server.remove().catch(() => {});
      throw error;
    }
    return server;
  }

  static at(place: Place): Server {
    return new Server(place);
  }

  get url(): string {
    return `http://127.0.0.1:${this.place.port}`;
  }

  compose(args: string[], input?: string): Promise<string> {
    const { project, image, port } = this.place;
    const deploy = join(root, "deploy");
    const env = {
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
    };
    return run("docker", ["compose", ...args], { input, env });
  }

  async up(): Promise<void> {
    await this.compose(["up", "-d", "--wait"]);
  }

  /** Xóa mọi container và mạng, chỉ giữ volume, như make local-down. Log của chúng mất theo. */
  async down(): Promise<void> {
    await this.compose(["down"]);
  }

  async remove(): Promise<void> {
    await this.compose(["down", "--volumes", "--remove-orphans"]);
  }

  logs(): Promise<string> {
    return this.compose(["logs", "--no-color", "--timestamps", "server", "migrate", "caddy"]);
  }

  /** Tạo một quản lý bằng lệnh trong docs/runbooks/deploy.md. */
  async createManager(username: string, name: string, secret = password): Promise<void> {
    const args = ["exec", "-T", "server", "/coffee-server", "create-manager"];
    await this.compose([...args, "--username", username, "--display-name", name], `${secret}\n`);
  }

  /** Chạy một câu SQL, để đối chiếu dữ liệu hoặc tạo tình huống mà app không tự tạo được, như phiên hết hạn. */
  async sql(query: string): Promise<string> {
    const psql = ["psql", "-U", "coffee", "-X", "-A", "-t", "-v", "ON_ERROR_STOP=1", "-c", query];
    return (await this.compose(["exec", "-T", "postgres", ...psql])).trim();
  }

  /** Giá trị JSON mà một câu SQL trả về. */
  async json<T>(query: string): Promise<T> {
    return JSON.parse(await this.sql(query)) as T;
  }
}

/** Biến môi trường mà global setup để lại cho các process chạy test. */
export const shared = { server: "E2E_SERVER", webhost: "E2E_WEBHOST" };

/** Server dùng chung của mọi test, trừ test tự bật server riêng. */
export const sharedServer = (): Server => Server.at(JSON.parse(process.env[shared.server] ?? "") as Place);

/** Bật một server riêng cho một test, từ image đã build. Phải `remove` khi xong. */
export const ownServer = (): Promise<Server> => {
  const { project, image } = sharedServer().place;
  return Server.start(`${project}-${randomUUID().slice(0, 8)}`, image);
};
