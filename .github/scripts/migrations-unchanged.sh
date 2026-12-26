#!/usr/bin/env bash
# Báo lỗi khi HEAD sửa, xóa hoặc đổi tên migration đã có ở commit gốc,
# hoặc thêm migration có số không lớn hơn các migration đó.
# Cách dùng: migrations-unchanged.sh <commit gốc>
set -euo pipefail

base=$1
dir=server/internal/db/migrations

git rev-parse --quiet --verify "$base^{commit}" >/dev/null || {
  echo "Không phải commit: '$base'" >&2
  exit 2
}

failed=0

# Gán vào biến để git lỗi thì script dừng.
changed=$(git diff --name-only --no-renames --diff-filter=a "$base" HEAD -- "$dir/*.sql")
if [ -n "$changed" ]; then
  echo "Migration đã merge không được sửa, xóa hay đổi tên. Hãy viết migration mới:" >&2
  echo "$changed" >&2
  failed=1
fi

# Số thứ tự ở đầu tên file; 10# để số có 0 ở đầu không bị đọc thành cơ số 8.
number() {
  local name=${1##*/}
  echo "$((10#${name%%_*}))"
}

latest=0
old=$(git ls-tree --name-only "$base" -- "$dir/")
while IFS= read -r file; do
  case $file in
    *.sql)
      n=$(number "$file")
      if [ "$n" -gt "$latest" ]; then latest=$n; fi
      ;;
  esac
done <<<"$old"

added=$(git diff --name-only --no-renames --diff-filter=A "$base" HEAD -- "$dir/*.sql")
while IFS= read -r file; do
  [ -n "$file" ] || continue
  if [ "$(number "$file")" -le "$latest" ]; then
    echo "$file: số phải lớn hơn $latest, là migration mới nhất đã merge." >&2
    failed=1
  fi
done <<<"$added"

exit "$failed"
