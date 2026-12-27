#!/usr/bin/env bash
# Tìm bí mật trong toàn bộ lịch sử Git của thư mục hiện tại.
# RANGE: HEAD (mặc định) là nhánh đang checkout; --all là mọi nhánh đã tải.
# Báo nhầm thì thêm đúng dòng Fingerprint trong log vào .gitleaksignore, không nới luật.
# Mã thoát: 0 sạch, 1 có bí mật, 2 thiếu lịch sử, 3 chưa quét được.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=.github/scripts/report.sh
. "$here/report.sh"

gitleaks=ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f

if [ "$(git rev-parse --is-shallow-repository)" != false ]; then
  echo "Checkout thiếu lịch sử, cần fetch-depth: 0" >&2
  exit 2
fi

# --diff-merges: git log mặc định không hiện nội dung chỉ có trong commit merge.
# Bỏ chú thích gitleaks:allow, vì nó cho qua cả dòng mà không cần lý do.
log=$(mktemp)
trap 'rm -f "$log"' EXIT
code=0
docker run --rm --network none \
  -e GIT_CONFIG_COUNT=1 -e GIT_CONFIG_KEY_0=safe.directory -e GIT_CONFIG_VALUE_0=/repo \
  -v "$PWD:/repo:ro" -v "$here/../gitleaks.toml:/gitleaks.toml:ro" "$gitleaks" \
  git --config /gitleaks.toml --redact --no-banner --no-color --verbose --ignore-gitleaks-allow --exit-code 10 \
  --gitleaks-ignore-path /repo --log-opts "--full-history --diff-merges=first-parent ${RANGE:-HEAD}" /repo 2>&1 | tee "$log" || code=${PIPESTATUS[0]}
# Khi lệnh git bên trong lỗi, gitleaks vẫn thoát 0 và báo "no leaks found".
if [ "$code" = 0 ] && { grep -q ' ERR \|^ERR ' "$log" || ! grep -q '\b[1-9][0-9]* commits scanned' "$log"; }; then
  code="git lỗi"
fi
case $code in
  0) notice "Không có bí mật trong lịch sử" "gitleaks đã quét xong." ;;
  10)
    error "Có bí mật trong lịch sử Git" "Repo công khai nên coi như đã lộ: đổi bí mật đó ngay, rồi mới sửa code. Xóa ở commit sau không đủ. Báo nhầm thì thêm Fingerprint trong log vào .gitleaksignore."
    exit 1
    ;;
  *)
    error "Chưa quét được bí mật" "gitleaks lỗi (mã: $code), thường vì không tải được image hoặc không đọc được lịch sử. Đây không phải là phát hiện bí mật. Chạy lại job này."
    exit 3
    ;;
esac
