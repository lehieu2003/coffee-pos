#!/usr/bin/env bash
# Test changed-parts.sh trên repo Git tạm.
set -euo pipefail

script=$(cd "$(dirname "$0")" && pwd)/changed-parts.sh
repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT

# Không dùng cấu hình và hook của máy đang chạy.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.com
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.com
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE

cd "$repo"
git init -q
mkdir -p api server desktop docs .github
echo "nội dung đủ dài để Git nhận ra khi file được chuyển chỗ" >server/old.sql
git add -A
git commit -qm base
base=$(git rev-parse HEAD)

failed=0

# expect <tên> <base> <các phần phải chạy>
expect() {
  local got
  if got=$("$script" "$2" 2>/dev/null); then
    got=$(sed -n 's/=true$//p' <<<"$got" | xargs)
  else
    got="lỗi"
  fi
  if [ "$got" = "$3" ]; then
    echo "ok    $1"
  else
    echo "FAIL  $1: chạy [$got], cần [$3]"
    failed=1
  fi
}

# changed <tên> <file> <các phần phải chạy>: một commit chỉ thêm file đó.
changed() {
  git reset -q --hard "$base"
  mkdir -p "$(dirname "$2")"
  echo x >"$2"
  git add -A
  git commit -qm change
  expect "$1" "$base" "$3"
}

all="api server desktop frontend deploy"
with_window="api server desktop frontend window deploy"

changed "server/ chạy cả deploy vì image đổi" server/main.go "server deploy"
changed "chỉ docs/" docs/a.md ""
changed "chỉ desktop/" desktop/main.go "desktop window"
changed "giao diện React chạy cả desktop vì app nhúng nó" desktop/frontend/src/app/App.tsx "desktop frontend"
changed "phần giao diện gọi Go chạy cả cửa sổ thật" desktop/frontend/src/platform/api.ts "desktop frontend window"
changed "cách build giao diện chạy cả cửa sổ thật" desktop/frontend/vite.config.ts "desktop frontend window"
changed "chỉ deploy/" deploy/compose.yaml "deploy"
changed ".dockerignore ảnh hưởng image" .dockerignore "deploy"
changed "api/ chạy tất cả" api/openapi.yaml "$all"
changed ".github/ chạy tất cả" .github/workflows/ci.yml "$with_window"
changed "Makefile chạy tất cả" Makefile "$all"
changed ".golangci.yml chạy tất cả" .golangci.yml "$all"
changed "tên có dấu" server/món.sql "server deploy"
changed "tên có dấu nháy" 'server/a"b.sql' "server deploy"
changed "tên có tab" $'server/a\tb.sql' "server deploy"
changed "tên có xuống dòng" $'server/a\nb.sql' "server deploy"
changed "dòng sau trong tên không phải đường dẫn" $'docs/a\nserver/b.sql' ""
changed "tên gần giống" serverless/a.go ""

git reset -q --hard "$base"
mkdir -p docs
git mv server/old.sql docs/old.sql
git commit -qm move
expect "chuyển từ server/ sang docs/" "$base" "server deploy"

expect "before toàn số 0" 0000000000000000000000000000000000000000 "$with_window"

# Commit có thật nhưng thiếu tree, nên git diff lỗi.
broken=$(git cat-file commit "$base" | sed '1s/.*/tree 1111111111111111111111111111111111111111/' |
  git hash-object -t commit -w --stdin --literally)
expect "git diff lỗi thì script lỗi" "$broken" "lỗi"

exit "$failed"
