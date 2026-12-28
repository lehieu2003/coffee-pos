#!/usr/bin/env bash
# Báo lỗi khi HEAD sửa, xóa hoặc đổi tên file migration đã có ở commit gốc,
# hoặc thêm file có tên sai dạng, hoặc có số không lớn hơn các migration đó.
# Cách dùng: migrations-unchanged.sh <commit gốc>
set -euo pipefail

# Để [a-z] không khớp chữ hoa hay chữ có dấu.
export LC_ALL=C

base=$1
dir=server/internal/platform/db/migrations
# Chỗ để migration trước khi server chia lớp. Chuyển chỗ thì được, miễn nội dung giữ nguyên.
old_dir=server/internal/db/migrations
pattern='^[0-9]{5}_[a-z0-9_]+\.sql$'

git rev-parse --quiet --verify "$base^{commit}" >/dev/null || {
  echo "Không phải commit: '$base'" >&2
  exit 2
}

base_dir=$dir
if git cat-file -e "$base:$old_dir" 2>/dev/null; then base_dir=$old_dir; fi

# Ghi ra file để lệnh git lỗi thì script dừng, không bị coi là danh sách rỗng.
# -z giữ nguyên mọi tên file, kể cả tên có dấu.
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git ls-tree -r -z --name-only "$base" -- "$base_dir/" >"$tmp/old"
git ls-tree -r -z --name-only HEAD -- "$dir/" >"$tmp/new"
git ls-tree -r -z --name-only HEAD -- "$old_dir/" >"$tmp/misplaced"

# entry <commit> <file>: quyền và mã nội dung của file, rỗng khi không có.
entry() { git ls-tree --format='%(objectmode) %(objectname)' "$1" -- "$2"; }

failed=0

while IFS= read -r -d '' file; do
  printf '%q: migration phải nằm trong %s.\n' "$file" "$dir" >&2
  failed=1
done <"$tmp/misplaced"

# Mọi số có đúng 5 chữ số nên so được bằng thứ tự chữ.
latest=00000
while IFS= read -r -d '' file; do
  name=${file#"$base_dir/"}
  if [ "$(entry "$base" "$file")" != "$(entry HEAD "$dir/$name")" ]; then
    printf '%q: đã merge nên không được sửa, xóa hay đổi tên. Hãy viết migration mới.\n' "$file" >&2
    failed=1
  fi
  if [[ $name =~ $pattern && ${name:0:5} > $latest ]]; then latest=${name:0:5}; fi
done <"$tmp/old"

while IFS= read -r -d '' file; do
  name=${file#"$dir/"}
  if [ -n "$(entry "$base" "$base_dir/$name")" ]; then continue; fi
  if ! [[ $name =~ $pattern ]]; then
    printf '%q: tên phải có dạng 00002_ten_ngan.sql.\n' "$file" >&2
    failed=1
  elif ! [[ ${name:0:5} > $latest ]]; then
    printf '%q: số phải lớn hơn %s, là migration mới nhất đã merge.\n' "$file" "$latest" >&2
    failed=1
  fi
done <"$tmp/new"

exit "$failed"
