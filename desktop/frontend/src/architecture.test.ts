import { execFileSync } from "node:child_process";
import { copyFileSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { afterAll, beforeAll, describe, expect, test } from "vitest";

/** Chạy linter với đúng cấu hình của repo trên các file cố ý viết sai, để biết từng luật trong docs/architecture.md còn bắt được lỗi. */

const lines = (n: number) => Array.from({ length: n }, (_, i) => `export const n${i} = ${i};`).join("\n");
const restricted = "no-restricted-imports";

const wrong: [what: string, file: string, code: string, rule: string][] = [
  ["shared biết platform", "shared/ui/A.ts", 'export { api } from "@/platform/api";', restricted],
  ["shared biết tính năng", "shared/ui/B.ts", 'export { x } from "@/features/menu";', restricted],
  ["shared đi vòng bằng đường tương đối", "shared/ui/C.ts", 'export { api } from "../../platform/api";', restricted],
  ["platform biết tính năng", "platform/a.ts", 'export { x } from "@/features/menu";', restricted],
  ["platform biết app", "platform/b.ts", 'export { App } from "@/app/App";', restricted],
  ["tính năng biết app", "features/menu/a.ts", 'export { App } from "@/app/App";', restricted],
  [
    "tính năng vào trong tính năng khác",
    "features/menu/b.ts",
    'export { x } from "@/features/staff/model/roles";',
    restricted,
  ],
  ["đi vòng sang tính năng khác", "features/menu/c.ts", 'export { x } from "../staff";', restricted],
  ["đi vòng từ thư mục con", "features/menu/api/a.ts", 'export { x } from "../../staff";', restricted],
  ["app vào trong tính năng", "app/a.ts", 'export { x } from "@/features/staff/model/roles";', restricted],
  ["gọi thẳng phần Go", "features/menu/api/b.ts", 'export { Session } from "@/generated/mygo";', restricted],
  ["model biết React", "features/menu/model/a.ts", 'export { useState } from "react";', restricted],
  [
    "model biết TanStack Query",
    "features/menu/model/b.ts",
    'export { useQuery } from "@tanstack/react-query";',
    restricted,
  ],
  ["model gọi API", "features/menu/model/c.ts", 'export { api } from "@/platform/api";', restricted],
  ["model biết truy vấn", "features/menu/model/d.ts", 'export { useMenu } from "../api/useMenu";', restricted],
  ["model biết thành phần", "features/menu/model/e.ts", 'export { Form } from "../components/Form";', restricted],
  ["model là một file cũng vậy", "features/auth/model.ts", 'export { login } from "./api";', restricted],
  ["thành phần gọi API", "features/menu/components/A.ts", 'export { api } from "@/platform/api";', restricted],
  ["thành phần tự truy vấn", "features/menu/components/B.ts", 'export { useMenu } from "../api/useMenu";', restricted],
  [
    "thành phần đọc phiên",
    "features/menu/components/C.ts",
    'export { useSession } from "@/platform/session";',
    restricted,
  ],
  ["shared đi vòng qua ..", "shared/ui/D.ts", 'export { x } from "@/shared/../features/menu";', restricted],
  ["shared đi lên một bậc", "shared/a.ts", 'export { x } from "../platform/api";', restricted],
  ["file ngoài mọi phần", "lib/a.ts", 'export { x } from "@/platform/api";', restricted],
  ["file ngay trong src", "helpers.ts", 'export { x } from "./platform/api";', restricted],
  ["file ngay trong features", "features/helpers.ts", 'export { x } from "./menu";', restricted],
  ["phần đã biết dùng file ngoài mọi phần", "features/menu/d.ts", 'export { x } from "@/lib/a";', restricted],
  ["platform dùng file ngoài mọi phần", "platform/c.ts", 'export { x } from "@/helpers";', restricted],
  ["đi vòng bằng ./..", "features/menu/e.ts", 'export { x } from "./../staff";', restricted],
  ["screen vào trong một phần con", "features/sales/screen.ts", 'export { x } from "./cart/store";', restricted],
  [
    "thành phần vào trong một phần con",
    "features/sales/components/A.ts",
    'export { x } from "../cart/store";',
    restricted,
  ],
  [
    "phần con vào trong phần con khác",
    "features/sales/checkout/a.ts",
    'export { x } from "../cart/store";',
    restricted,
  ],
  [
    "phần con dùng thành phần của tính năng",
    "features/sales/checkout/b.ts",
    'export { x } from "../components";',
    restricted,
  ],
  ["phần con dùng screen của tính năng", "features/sales/checkout/c.ts", 'export { x } from "../screen";', restricted],
  [
    "phần con dùng tính năng khác bằng đường tương đối",
    "features/sales/checkout/d.ts",
    'export { x } from "../../staff";',
    restricted,
  ],
  [
    "thành phần của phần con vào trong phần con khác",
    "features/sales/checkout/components/A.ts",
    'export { x } from "../../cart/store";',
    restricted,
  ],
  [
    "thành phần của phần con gọi API",
    "features/sales/checkout/components/B.ts",
    'export { x } from "../api/pay";',
    restricted,
  ],
  [
    "thành phần của phần con dùng screen của tính năng",
    "features/sales/checkout/components/C.ts",
    'export { x } from "../../screen";',
    restricted,
  ],
  [
    "truy vấn của phần con dùng thành phần",
    "features/sales/checkout/api/a.ts",
    'export { x } from "../components/Pay";',
    restricted,
  ],
  ["model của phần con gọi API", "features/sales/checkout/model/a.ts", 'export { x } from "../api/pay";', restricted],
  [
    "model của phần con biết React qua phần con khác",
    "features/sales/checkout/model/b.ts",
    'export { x } from "../../cart";',
    restricted,
  ],
  ["app vào trong phần con", "app/b.ts", 'export { x } from "@/features/sales/cart";', restricted],
  [
    "tính năng khác vào trong phần con",
    "features/settings/api/a.ts",
    'export { x } from "@/features/sales/cart";',
    restricted,
  ],
  ["truy vấn biết thành phần", "features/menu/api/c.ts", 'export { x } from "../components/Form";', restricted],
  ["truy vấn biết screen", "features/menu/api/d.ts", 'export { x } from "../screen";', restricted],
  [
    "truy vấn là một file biết thành phần",
    "features/auth/api.ts",
    'export { x } from "./components/Credentials";',
    restricted,
  ],
  ["model biết index", "features/menu/model/h.ts", 'export { x } from "../index";', restricted],
  ["model biết index qua ..", "features/menu/model/i.ts", 'export { x } from "..";', restricted],
  ["model biết hook của shared", "features/menu/model/j.ts", 'export { x } from "@/shared/hooks/useForm";', restricted],
  [
    "model biết thành phần của shared",
    "features/menu/model/k.ts",
    'export { x } from "@/shared/ui/toast";',
    restricted,
  ],
  ["thành phần biết screen", "features/menu/components/E.ts", 'export { x } from "../screen";', restricted],
  ["thành phần biết index", "features/menu/components/F.ts", 'export { x } from "../index";', restricted],
  ["thành phần biết index qua ..", "features/menu/components/G.ts", 'export { x } from "..";', restricted],
  ["thành phần đọc file", "features/menu/components/H.ts", 'export { x } from "@/platform/files";', restricted],
  [
    "thành phần vòng qua model",
    "features/menu/components/I.ts",
    'export { x } from "../model/../api/useMenu";',
    restricted,
  ],
  [
    "thành phần gọi fetch",
    "features/menu/components/J.ts",
    'export const a = () => fetch("/x");',
    "no-restricted-globals",
  ],
  [
    "gọi window.fetch",
    "features/menu/api/e.ts",
    'export const a = () => window.fetch("/x");',
    "no-restricted-properties",
  ],
  ["vòng chỉ gồm kiểu", "features/orders/index.ts", 'export type { Shift } from "@/features/shift";', "no-cycle"],
  ["import vòng", "features/menu/model/f.ts", 'import { g } from "./g";\nexport const f = () => g;', "no-cycle"],
  [
    "hai thành phần một file",
    "features/menu/components/D.tsx",
    "export const A = () => <p />;\nexport const B = () => <p />;",
    "no-multi-comp",
  ],
  ["file dài hơn 300 dòng", "features/menu/model/long.ts", lines(301), "max-lines"],
  ["file test dài hơn 500 dòng", "features/menu/long.test.ts", lines(501), "max-lines"],
  [
    "thành phần dài hơn 200 dòng",
    "features/menu/components/Long.tsx",
    `export function Long() {\n${"  void 0;\n".repeat(200)}  return <p />;\n}`,
    "max-lines-per-function",
  ],
];

/** Phần của platform mà thành phần được dùng. File mới trong platform mà linter chưa chặn thì test này báo. */
const forComponents = ["errors.ts", "unsaved.ts", "ProductImage.tsx"];
for (const file of readdirSync("src/platform").filter((f) => !f.includes(".test.") && !forComponents.includes(f))) {
  const name = file.replace(/\.tsx?$/, "");
  const code = `export { x } from "@/platform/${name}";`;
  wrong.push([`thành phần dùng platform/${name}`, `features/menu/components/platform-${name}.ts`, code, restricted]);
}

const right: [file: string, code: string][] = [
  ["features/menu/model/g.ts", 'import { f } from "./f";\nexport const g = () => f;'],
  ["features/menu/model/ok.ts", 'import type { Schemas } from "@/platform/api";\nexport type Menu = Schemas["Menu"];'],
  ["features/menu/api/ok.ts", 'export { api } from "@/platform/api";\nexport { menu } from "../model/menu";'],
  ["features/menu/components/Ok.ts", 'import type { MenuData } from "../api/useMenu";\nexport type Data = MenuData;'],
  [
    "features/menu/components/Ok2.ts",
    'export { isUnclear } from "@/platform/errors";\nexport { x } from "@/features/staff";',
  ],
  ["features/menu/screen.ts", 'export { useMenu } from "./api/useMenu";\nexport { can } from "@/platform/session";'],
  ["features/shift/index.ts", 'import type { x } from "@/features/orders";\nexport type Shift = typeof x;'],
  [
    "features/sales/screen.tsx",
    'export { x } from "./cart";\nexport { y } from "./checkout";\nexport { z } from "./components/A";',
  ],
  ["features/sales/components/Ok.ts", 'export { x } from "../cart";\nexport { y } from "../checkout";'],
  ["features/sales/api/ok.ts", 'export { x } from "../cart";\nexport { y } from "../model/total";'],
  ["features/sales/model/ok.ts", 'import type { x } from "../cart";\nexport type X = typeof x;'],
  ["features/sales/checkout/index.ts", 'export { x } from "../cart";\nexport { y } from "./components/Pay";'],
  ["features/sales/checkout/components/Ok.ts", 'export { x } from "../../cart";\nexport { y } from "../model/change";'],
  ["features/sales/checkout/api/ok.ts", 'export { x } from "../../cart";\nexport { api } from "@/platform/api";'],
  ["features/sales/checkout/model/ok.ts", 'import type { x } from "../../cart";\nexport type X = typeof x;'],
  ["platform/ok.ts", 'export { Session } from "@/generated/mygo";\nexport const get = () => fetch("/x");'],
  ["shared/ui/Ok.ts", 'export { formatMoney } from "@/shared/format/money";\nexport { x } from "./press";'],
  ["app/ok.ts", 'export { roleNames } from "@/features/staff";'],
];

describe("linter chặn", () => {
  const dir = mkdtempSync(join(tmpdir(), "coffee-lint-"));
  let found: { filename: string; code: string }[] = [];
  const at = (file: string) => found.filter(({ filename }) => filename === `src/${file}`).map(({ code }) => code);

  beforeAll(() => {
    for (const name of ["oxlint.config.ts", "tsconfig.json"]) copyFileSync(name, join(dir, name));
    for (const [file, code] of [...wrong.map(([, name, text]) => [name, text] as const), ...right]) {
      const path = join(dir, "src", file);
      mkdirSync(dirname(path), { recursive: true });
      writeFileSync(path, `${code}\n`);
    }
    let output: string;
    try {
      output = execFileSync(resolve("node_modules/.bin/oxlint"), ["--format", "json"], { cwd: dir, encoding: "utf8" });
    } catch (err) {
      // Linter thoát với mã 1 khi thấy lỗi.
      output = (err as { stdout: string }).stdout;
    }
    ({ diagnostics: found } = JSON.parse(output) as { diagnostics: typeof found });
  });
  afterAll(() => rmSync(dir, { recursive: true }));

  test.each(wrong)("%s", (_, file, __, rule) => {
    expect(at(file).join()).toContain(rule);
  });

  test("nhưng không chặn import đúng chiều", () => {
    // Vài file nằm trong vòng của ca sai ở trên, nên chỉ được có lỗi đó.
    const wrongly = right.flatMap(([file]) => at(file).map((code) => `${file}: ${code}`));
    expect(wrongly.filter((text) => !text.includes("no-cycle"))).toEqual([]);
  });
});

/** Số dòng của từng khối JSX sau `return (`. Prettier đã thụt lề đều, nên dấu đóng nằm cùng cột với `return`. */
function blocks(source: string): number[] {
  const text = source.split("\n");
  return text.flatMap((line, start) => {
    const indent = /^(\s*)return \($/.exec(line)?.[1];
    if (indent === undefined || !text[start + 1]?.trimStart().startsWith("<")) return [];
    return [text.indexOf(`${indent});`, start) - start - 1];
  });
}

describe("điều linter không có luật sẵn", () => {
  const files = readdirSync("src", { recursive: true, encoding: "utf8" }).filter((f) => /(?<!\.test)\.tsx$/.test(f));
  const read = (file: string) => readFileSync(`src/${file}`, "utf8");

  test("khối JSX dài tối đa 80 dòng", () => {
    expect(blocks(`  return (\n${"    <p />\n".repeat(81)}  );`)).toEqual([81]);
    expect(files.filter((file) => blocks(read(file)).some((n) => n > 80))).toEqual([]);
  });

  test("không có hàm renderX()", () => {
    const helper = /\b(?:const|function) render[A-Z]\w*/;
    expect(helper.test("const renderRow = () => null")).toBe(true);
    expect(files.filter((file) => !file.startsWith("test/") && helper.test(read(file)))).toEqual([]);
  });

  test("tên file thành phần trùng tên thành phần", () => {
    const named = files.filter((file) => /(?:^|\/)[A-Z]\w*\.tsx$/.test(file));
    expect(named.length).toBeGreaterThan(30);
    const missing = named.filter((file) => {
      const name = file.replace(/^.*\/|\.tsx$/g, "");
      return !new RegExp(`(?:function|const|class) ${name}\\b`).test(read(file));
    });
    expect(missing).toEqual([]);
  });
});
