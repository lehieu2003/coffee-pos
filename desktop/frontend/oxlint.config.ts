import type { OxlintConfig, OxlintOverride } from "oxlint";

/**
 * Luật của giao diện. Hướng phụ thuộc theo docs/architecture.md; `src/architecture.test.ts` chứng minh từng luật bắt được
 * lỗi, nên đổi luật ở đây thì thêm ca vào đó.
 *
 * `only` nói những đường được phép, `ban` nói điều vẫn cấm trong số đó.
 */

interface Pattern {
  group?: string[];
  regex?: string;
  message: string;
  allowTypeImports?: boolean;
}

/** Cấm các đường dẫn khớp biểu thức; `typesOk` là vẫn được `import type`. */
const ban = (regex: string, message: string, typesOk = false): Pattern => ({
  regex,
  message,
  allowTypeImports: typesOk,
});

/** Trong các đường dẫn bắt đầu bằng `from`, chỉ cho phép `allowed`. */
const only = (from: "@/" | "../" | "./", allowed: string[], message: string): Pattern => ({
  group: [`${from}**`, ...(from === "../" ? [".."] : []), ...allowed.map((path) => `!${path}`)],
  message,
});

const everywhere = [
  ban("[^./][^/]*/\\.\\.(/|$)|^\\./\\.\\.|/$", "Không đi vòng bằng `..` ở giữa đường dẫn hay `/` ở cuối."),
];
const noGo = ban("^(mygo-runtime|@/generated)(/|$)", "Chỉ platform gọi phần Go và biết kiểu sinh ra. Dùng @/platform.");

const useAlias = "Ra khỏi phần của mình thì dùng @/, để linter thấy hướng phụ thuộc.";
const viaIndex = "Phần khác của tính năng, như sales/cart, chỉ được dùng qua index.ts của nó.";
const layersOnly = "Tính năng khác chỉ được dùng qua @/features/<tên>. Không dùng app hay file ngoài các phần đã biết.";
const viaProps = "Thành phần nhận dữ liệu và việc ghi qua props; kiểu thì import type.";
const pureModel = "model chỉ lấy kiểu từ platform, hook và phần khác, vì chúng kéo theo React và API: import type.";

const inner = ["@/platform/**", "@/shared/**"];
const fromFeature = only("@/", [...inner, "@/features/*"], layersOnly);

type Layer = "model" | "api" | "components";

/** Cấm lớp ngoài, màn và index nằm ở `at`, trừ các lớp trong `except`. */
const noOuter = (at: string, except: Layer[] = []): Pattern => {
  const others = (["model", "api", "components"] as const).filter((layer) => !except.includes(layer));
  return ban(
    `^${at.replaceAll(".", "\\.")}((${others.join("|")})(/|$)|(screen|index|testing)(\\.|$)|[A-Z])`,
    "Lớp trong không biết lớp ngoài, màn hay index của tính năng chứa nó.",
  );
};

const modelRules = [
  ban("^(react|react-dom|@tanstack|@radix-ui|@phosphor-icons)(/|$)", "model là quy tắc thuần, không biết React."),
  ban("^@/(platform|shared/hooks|features)/", pureModel, true),
  only("@/", ["@/platform/**", "@/features/*", "@/shared/format/**", "@/shared/hooks/**"], pureModel),
];
const componentRules = [
  ban("^\\.\\./api(/|$)", viaProps, true),
  ban("^@/platform/(api|changes|files|query|screen|session|useList|usePanel|useProductImage)$", viaProps, true),
  fromFeature,
];

/** Luật import của `files`. Linter dừng ở `only` đầu tiên cho phép đường dẫn, nên mọi `ban` được xếp lên trước. */
const imports = (files: string[], ...patterns: Pattern[]): OxlintOverride => {
  const all = [...everywhere, ...patterns];
  const sorted = [...all.filter((p) => p.regex), ...all.filter((p) => p.group)];
  return { files, rules: { "no-restricted-imports": ["error", { patterns: sorted }] } };
};

/** Ba lớp của một tính năng (`src/features/menu`) hoặc của một phần con (`src/features/sales/cart`). */
function layers(root: string, part: boolean) {
  // Từ một lớp, phần ngang hàng là ../cart khi lớp thuộc tính năng, và ../../cart khi lớp thuộc một phần con.
  const siblings = part ? "../../" : "../";
  const owner = part ? [noOuter("../../")] : [];
  const pick = (...own: Layer[]) => [
    ...owner,
    noOuter("../", own),
    only("../", [`${siblings}*`, ...own.flatMap((layer) => [`../${layer}`, `../${layer}/**`])], viaIndex),
  ];
  const up = `^${siblings.replaceAll(".", "\\.")}[^/.]+$`;
  return [
    imports([`${root}/model/**`], noGo, ban(up, pureModel, true), ...pick(), ...modelRules),
    imports([`${root}/api/**`], noGo, ...pick("model"), fromFeature),
    imports([`${root}/components/**`], noGo, ...pick("model", "api"), ...componentRules),
  ];
}

/** File ở gốc: screen.tsx, index.ts, và `model.ts` hay `api.ts` khi tính năng nhỏ nên không cần thư mục. */
function rootFiles(root: string, part: boolean) {
  const up = part ? [noOuter("../"), only("../", ["../*"], viaIndex)] : [only("../", [], useAlias)];
  const down = only("./", ["./*", "./model/**", "./api/**", "./components/**"], viaIndex);
  return [
    imports([`${root}/*`], noGo, ...up, down, fromFeature),
    imports(
      [`${root}/model.ts`],
      noGo,
      noOuter("./"),
      ban("^\\.\\.?/[^/.]+$", pureModel, true),
      ...up,
      down,
      ...modelRules,
    ),
    imports([`${root}/api.ts`], noGo, noOuter("./", ["model"]), ...up, down, fromFeature),
  ];
}

const calls = ["fetch", "XMLHttpRequest", "WebSocket", "EventSource"];
const viaApi = "Gọi server qua @/platform/api.";

export default {
  plugins: ["typescript", "react", "jsx-a11y", "import", "vitest"],
  categories: { correctness: "error", suspicious: "error" },
  rules: {
    "react/rules-of-hooks": "error",
    "react/exhaustive-deps": "error",
    "react/no-danger": "error",
    "react/react-in-jsx-scope": "off",
    "import/no-unassigned-import": "off",
    "jsx-a11y/prefer-tag-over-role": "off",
    "no-console": "error",
    "no-eval": "error",
    "typescript/no-explicit-any": "error",
    "typescript/no-non-null-assertion": "error",
    "react/no-multi-comp": "error",
    "import/no-cycle": ["error", { ignoreTypes: false }],
    "max-lines": ["error", { max: 300 }],
    "max-lines-per-function": ["error", { max: 200 }],
    "no-restricted-globals": ["error", ...calls.map((name) => ({ name, message: viaApi }))],
    "no-restricted-properties": [
      "error",
      ...["window", "globalThis", "self"].flatMap((object) =>
        calls.map((property) => ({ object, property, message: viaApi })),
      ),
    ],
  },
  ignorePatterns: ["dist", "src/generated"],
  // Luật đứng sau thay luật đứng trước cho cùng một file.
  overrides: [
    // Mặc định: file không thuộc phần nào thì không dùng được gì của app, nên không thành đường vòng.
    imports(
      ["src/**"],
      noGo,
      ban("^(\\.|@/)", "File phải nằm trong app, features/<tên>, platform hoặc shared, xem docs/architecture.md."),
    ),
    imports(["src/shared/**"], noGo, only("../", [], useAlias), only("@/", ["@/shared/**"], "shared chỉ dùng shared.")),
    imports(
      ["src/platform/**"],
      only("../", [], useAlias),
      only("@/", [...inner, "@/generated/**"], "platform không biết tính năng hay app."),
    ),
    imports(
      ["src/app/**"],
      noGo,
      only("../", [], useAlias),
      only("@/", [...inner, "@/features/*", "@/app/**", "@/styles.css"], layersOnly),
    ),
    ...rootFiles("src/features/*", false),
    ...rootFiles("src/features/*/*", true),
    ...layers("src/features/*", false),
    ...layers("src/features/*/*", true),
    {
      files: ["src/platform/**"],
      rules: { "no-restricted-globals": "off", "no-restricted-properties": "off" },
    },
    {
      files: ["src/**/*.test.{ts,tsx}", "src/test/**", "src/features/**/{testing.tsx,fixtures.ts}", "e2e/**"],
      rules: {
        "no-restricted-imports": "off",
        "no-restricted-globals": "off",
        "no-restricted-properties": "off",
        "react/no-multi-comp": "off",
        "max-lines-per-function": "off",
        "max-lines": ["error", { max: 500 }],
      },
    },
  ],
} satisfies OxlintConfig;
