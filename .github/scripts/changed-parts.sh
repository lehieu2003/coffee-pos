#!/usr/bin/env bash
# In ra phần nào phải chạy CI, so commit gốc với HEAD.
# Cách dùng: changed-parts.sh <commit gốc>
set -euo pipefail

base=$1
api=false server=false desktop=false frontend=false window=false deploy=false

run_all() {
  api=true server=true desktop=true frontend=true deploy=true
}

if git rev-parse --quiet --verify "$base^{commit}" >/dev/null; then
  # Ghi ra file để git diff lỗi thì script dừng, không bị coi là không có thay đổi.
  # -z giữ nguyên mọi tên file; không có nó, Git đổi "món.sql" thành chuỗi trong dấu nháy.
  files=$(mktemp)
  trap 'rm -f "$files"' EXIT
  git diff -z --name-only --no-renames "$base" HEAD >"$files"

  while IFS= read -r -d '' file; do
    printf 'Đổi: %q\n' "$file" >&2
    # Cửa sổ thật chỉ thử lại khi đổi thứ nó phụ thuộc: phần Go, cách build giao diện, và phần giao diện nói chuyện với Go.
    # Máy macOS của GitHub thường thiếu, nên các thay đổi giao diện khác chỉ thử cửa sổ sau khi vào main.
    case $file in
      desktop/frontend/src/platform/* | desktop/frontend/src/generated/mygo.ts) window=true ;;
      desktop/frontend/src/* | desktop/frontend/e2e/*) ;;
      desktop/* | .github/workflows/ci.yml | .github/actions/frontend/*) window=true ;;
    esac
    case $file in
      api/* | .github/* | Makefile | .golangci.yml) run_all ;;
      server/*) server=true deploy=true ;;
      # App nhúng giao diện React, nên giao diện đổi thì cả app phải build và thử lại.
      desktop/frontend/*) desktop=true frontend=true ;;
      desktop/*) desktop=true ;;
      deploy/* | .dockerignore) deploy=true ;;
    esac
  done <"$files"
else
  echo "Không có commit gốc để so sánh, chạy tất cả." >&2
  run_all
  window=true
fi

printf '%s\n' "api=$api" "server=$server" "desktop=$desktop" "frontend=$frontend" "window=$window" "deploy=$deploy"
