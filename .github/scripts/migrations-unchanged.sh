#!/usr/bin/env bash
# Báo lỗi khi HEAD sửa, xóa hoặc đổi tên file migration đã có ở commit gốc,
# hoặc thêm file có tên sai dạng, hoặc có số không lớn hơn các migration đó.
# Cách dùng: migrations-unchanged.sh <commit gốc>
set -euo pipefail

# Để [a-z] không khớp chữ hoa hay chữ có dấu.
export LC_ALL=C

base=$1
dir=server/internal/db/migrations
pattern='^[0-9]{5}_[a-z0-9_]+\.sql$'

git rev-parse --quiet --verify "$base^{commit}" >/dev/null || {
  echo "Không phải commit: '$base'" >&2
  exit 2
}

# Ghi ra file để lệnh git lỗi thì script dừng, không bị coi là danh sách rỗng.
# -z giữ nguyên mọi tên file, kể cả tên có dấu.
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git ls-tree -r -z --name-only "$base" -- "$dir/" >"$tmp/old"
git diff -z --name-only --no-renames --diff-filter=a "$base" HEAD -- "$dir/" >"$tmp/changed"
git diff -z --name-only --no-renames --diff-filter=A "$base" HEAD -- "$dir/" >"$tmp/added"

failed=0

while IFS= read -r -d '' file; do
  printf '%q: đã merge nên không được sửa, xóa hay đổi tên. Hãy viết migration mới.\n' "$file" >&2
  failed=1
done <"$tmp/changed"

# Mọi số có đúng 5 chữ số nên so được bằng thứ tự chữ.
latest=00000
while IFS= read -r -d '' file; do
  name=${file#"$dir/"}
  if [[ $name =~ $pattern && ${name:0:5} > $latest ]]; then latest=${name:0:5}; fi
done <"$tmp/old"

while IFS= read -r -d '' file; do
  name=${file#"$dir/"}
  if ! [[ $name =~ $pattern ]]; then
    printf '%q: tên phải có dạng 00002_ten_ngan.sql.\n' "$file" >&2
    failed=1
  elif ! [[ ${name:0:5} > $latest ]]; then
    printf '%q: số phải lớn hơn %s, là migration mới nhất đã merge.\n' "$file" "$latest" >&2
    failed=1
  fi
done <"$tmp/added"

exit "$failed"
