#!/usr/bin/env bash
# Tìm bí mật trong toàn bộ lịch sử Git của thư mục hiện tại: nội dung file và commit message.
# RANGE: HEAD (mặc định) là nhánh đang checkout; --all là mọi nhánh đã tải.
# Báo nhầm thì thêm đúng dòng Fingerprint trong log vào .gitleaksignore, không nới luật.
# Mã thoát: 0 sạch, 1 có bí mật, 2 thiếu lịch sử, 3 chưa quét được.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=.github/scripts/report.sh
. "$here/report.sh"

gitleaks=ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f
range=${RANGE:-HEAD}

if [ "$(git rev-parse --is-shallow-repository)" != false ]; then
  echo "Checkout thiếu lịch sử, cần fetch-depth: 0" >&2
  exit 2
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
log=$work/log
mkdir "$work/report"

not_scanned() {
  error "Chưa quét được bí mật" "gitleaks lỗi ($1), thường vì không tải được image hoặc không đọc được lịch sử. Đây không phải là phát hiện bí mật. Chạy lại job này."
  exit 3
}

# scan <dòng phải có trong log> <lệnh con và tham số của gitleaks...>. Trả về 1 khi có bí mật.
# Bỏ chú thích gitleaks:allow, vì nó cho qua cả dòng mà không cần lý do.
scan() {
  local proof=$1 code=0
  shift
  docker run --rm -i --network none \
    -e GIT_CONFIG_COUNT=1 -e GIT_CONFIG_KEY_0=safe.directory -e GIT_CONFIG_VALUE_0=/repo \
    -v "$PWD:/repo:ro" -v "$here/../gitleaks.toml:/gitleaks.toml:ro" -v "$work/report:/report" "$gitleaks" "$@" \
    --config /gitleaks.toml --redact --no-banner --no-color --verbose --ignore-gitleaks-allow --exit-code 10 \
    --gitleaks-ignore-path /repo 2>&1 | tee "$log" || code=${PIPESTATUS[0]}
  case $code in
    # Khi lệnh git bên trong lỗi, gitleaks vẫn thoát 0 và báo "no leaks found".
    0) if grep -q ' ERR \|^ERR ' "$log" || ! grep -qE "$proof" "$log"; then not_scanned "không đọc được dữ liệu"; fi ;;
    10) return 1 ;;
    *) not_scanned "mã $code" ;;
  esac
}

found=false

echo "== Nội dung file"
# --diff-merges: git log mặc định không hiện nội dung chỉ có trong commit merge.
scan '(^|[^0-9])[1-9][0-9]* commits scanned' git /repo \
  --log-opts "--full-history --diff-merges=first-parent $range" </dev/null || found=true

echo "== Commit message"
# Cũ trước, để số dòng trong Fingerprint không đổi khi có thêm commit. Dòng chứa mã commit được thay bằng
# dòng trống trước khi quét, để không bị nhầm là bí mật mà số dòng vẫn khớp.
git log --reverse --format='%x01%H%n%B' "$range" >"$work/log-messages" || not_scanned "git log"
marker=$'^\001[0-9a-f]{40}$'
LC_ALL=C sed -E "s/$marker//" "$work/log-messages" >"$work/messages"
if ! scan 'scanned ~[1-9]' stdin --report-format json --report-path /report/messages.json <"$work/messages"; then
  found=true
  # Log của chế độ stdin không có số dòng và Fingerprint.
  jq -r '.[] | [.StartLine, .Fingerprint] | @tsv' "$work/report/messages.json" >"$work/found"
  while IFS=$'\t' read -r line fingerprint; do
    commit=$(head -n "$line" "$work/log-messages" | LC_ALL=C grep -E "$marker" | tail -n 1 | tr -d '\001')
    echo "Trong message của commit $commit. Fingerprint: $fingerprint"
  done <"$work/found"
fi

if [ "$found" = true ]; then
  error "Có bí mật trong lịch sử Git" "Repo công khai nên coi như đã lộ: đổi bí mật đó ngay, rồi mới sửa code. Xóa ở commit sau không đủ. Báo nhầm thì thêm Fingerprint trong log vào .gitleaksignore."
  exit 1
fi
notice "Không có bí mật trong lịch sử" "gitleaks đã quét xong nội dung file và commit message."
