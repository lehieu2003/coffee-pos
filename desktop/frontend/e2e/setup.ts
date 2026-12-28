import { randomUUID } from "node:crypto";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { run, root, Server, shared } from "./server";
import { startWebhost } from "./webhost";

/**
 * Build image của server và webhost, rồi bật một bộ dùng chung cho các test. Trả về hàm xóa mọi container, volume, mạng,
 * image và file mà lượt chạy này đã tạo.
 */
export default async function setup(): Promise<() => Promise<void>> {
  const project = `coffee-pos-web-${randomUUID().slice(0, 8)}`;
  const image = `coffee-pos-server:${project}`;
  const temporary = await mkdtemp(join(tmpdir(), "coffee-e2e-"));
  const binary = join(temporary, process.platform === "win32" ? "webhost.exe" : "webhost");
  let webhost: Awaited<ReturnType<typeof startWebhost>> | undefined;
  const teardown = async () => {
    await webhost?.stop();
    // Test bị ngắt giữa chừng có thể để lại server riêng của nó; tên của nó bắt đầu bằng tên của lượt này.
    const left = JSON.parse(await run("docker", ["compose", "ls", "--all", "--format", "json"])) as { Name: string }[];
    const mine = new Set([project, ...left.map(({ Name }) => Name).filter((name) => name.startsWith(`${project}-`))]);
    await Promise.all([...mine].map((name) => Server.at({ project: name, image, port: 0 }).remove()));
    await run("docker", ["image", "rm", image]);
    await rm(temporary, { recursive: true, force: true });
  };

  try {
    const [server] = await Promise.all([
      Server.at({ project, image, port: 0 })
        .compose(["build", "--quiet"])
        .then(() => Server.start(project, image)),
      run("go", ["build", "-o", binary, "./internal/webhost"], { cwd: join(root, "desktop") }),
    ]);
    webhost = await startWebhost(binary, server.url);
    process.env[shared.server] = JSON.stringify(server.place);
    process.env[shared.webhost] = binary;
    process.env.WEBHOST_URL = webhost.url;
  } catch (error) {
    await teardown().catch(() => {});
    throw error;
  }
  return teardown;
}
