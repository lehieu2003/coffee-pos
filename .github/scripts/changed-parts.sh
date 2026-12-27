#!/usr/bin/env bash
# In ra phần nào phải chạy CI, so commit gốc với HEAD.
# Cách dùng: changed-parts.sh <commit gốc>
set -euo pipefail

base=$1
api=false server=false desktop=false frontend=false deploy=false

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
fi

printf '%s\n' "api=$api" "server=$server" "desktop=$desktop" "frontend=$frontend" "deploy=$deploy"
