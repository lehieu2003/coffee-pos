#!/usr/bin/env bash
# Test migrations-unchanged.sh trên repo Git tạm.
set -euo pipefail

script=$(cd "$(dirname "$0")" && pwd)/migrations-unchanged.sh
repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT

# Không dùng cấu hình và hook của máy đang chạy.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.com
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.com
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE

cd "$repo"
git init -q
dir=server/internal/platform/db/migrations
mkdir -p "$dir"
echo x >README.md
git add -A
git commit -qm empty
empty=$(git rev-parse HEAD)
echo "CREATE TABLE a (id int);" >"$dir/00001_init.sql"
echo "CREATE TABLE b (id int);" >"$dir/00009_b.sql"
git add -A
git commit -qm base
base=$(git rev-parse HEAD)

failed=0

# expect <tên> <base> <mã thoát>: commit thay đổi đang có rồi chạy script.
expect() {
  local got=0
  git add -A
  git commit -qm change --allow-empty
  "$script" "$2" >/dev/null 2>&1 || got=$?
  if [ "$got" = "$3" ]; then
    echo "ok    $1"
  else
    echo "FAIL  $1: mã thoát $got, cần $3"
    failed=1
  fi
  git reset -q --hard "$base"
}

expect "không đổi gì" "$base" 0

expect "nhánh đích chưa có migration" "$empty" 0

echo "-- mới" >"$dir/00010_c.sql"
expect "thêm migration" "$base" 0

# Các tên phải bị từ chối. Tên có dấu kiểm tra cả việc Git đổi tên file thành chuỗi trong dấu nháy.
for name in abc.sql 00002x.sql 00012x.sql 00012_món.sql 00012_Ten.sql 0012_c.sql 00012_.sql README.md \
  $'00012_a\n.sql' sub/00012_c.sql; do
  mkdir -p "$(dirname "$dir/$name")"
  echo "-- mới" >"$dir/$name"
  expect "tên sai $(printf %q "$name")" "$base" 1
done

echo "-- mới" >"$dir/00010_c.sql"
echo "-- mới" >"$dir/00012_món.sql"
expect "một tên đúng, một tên sai" "$base" 1

echo "-- sửa" >>"$dir/00001_init.sql"
expect "sửa migration đã merge" "$base" 1

git rm -q "$dir/00001_init.sql"
expect "xóa migration đã merge" "$base" 1

git mv "$dir/00001_init.sql" "$dir/00010_init.sql"
expect "đổi tên migration đã merge" "$base" 1

echo "-- mới" >"$dir/00009_c.sql"
expect "trùng số với migration đã merge" "$base" 1

echo "-- mới" >"$dir/00008_c.sql"
expect "số nhỏ hơn migration đã merge" "$base" 1

# Commit gốc còn để migration ở chỗ cũ, trước khi server chia lớp.
old_dir=server/internal/db/migrations
mkdir -p "$(dirname "$old_dir")"
git mv "$dir" "$old_dir"
git commit -qm old
base=$(git rev-parse HEAD)
move() {
  mkdir -p "$(dirname "$dir")"
  git mv "$old_dir" "$dir"
}

move
expect "chuyển chỗ nguyên vẹn" "$base" 0

move
echo "-- mới" >"$dir/00010_c.sql"
expect "chuyển chỗ và thêm migration" "$base" 0

move
echo "-- sửa" >>"$dir/00001_init.sql"
expect "chuyển chỗ và sửa" "$base" 1

move
git rm -qf "$dir/00001_init.sql"
expect "chuyển chỗ và xóa" "$base" 1

move
echo "-- mới" >"$dir/00008_c.sql"
expect "chuyển chỗ và thêm số nhỏ hơn" "$base" 1

echo "-- mới" >"$old_dir/00010_c.sql"
expect "còn để migration ở chỗ cũ" "$base" 1

expect "base không phải commit" khong-co 2

# Commit có thật nhưng thiếu tree, nên lệnh git lỗi.
broken=$(git cat-file commit "$base" | sed '1s/.*/tree 1111111111111111111111111111111111111111/' |
  git hash-object -t commit -w --stdin --literally)
expect "git lỗi thì script lỗi" "$broken" 128

exit "$failed"
