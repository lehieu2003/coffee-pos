#!/usr/bin/env bash
# Quét image đã đẩy bằng Trivy, trên cả hai kiến trúc. Cách dùng: scan-image.sh <image>@sha256:<digest>
# Chỉ chặn lỗi HIGH, CRITICAL đã có bản vá. Bỏ qua có thời hạn: .github/vuln-ignore.txt.
# TRIVY_USERNAME, TRIVY_PASSWORD: tùy chọn, để đọc image riêng tư.
# Mã thoát: 0 sạch, 1 có lỗ hổng, 2 tham số hoặc danh sách bỏ qua sai, 3 chưa quét được.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=.github/scripts/report.sh
. "$here/report.sh"

trivy=ghcr.io/aquasecurity/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36
image=${1:-}
[[ $image =~ @sha256:[0-9a-f]{64}$ ]] || { echo "Cần image ghim theo digest: <image>@sha256:<64 ký tự hex>" >&2; exit 2; }

work=$(mktemp -d)
trap 'rm -rf "$work" 2>/dev/null || true' EXIT
"$here/vuln-ignore.sh" >"$work/ignore" || exit 2

# run <tham số của docker run...>: thử tối đa 3 lần. Đặt code là 0 hoặc 10; lỗi khác thì dừng.
run() {
  local attempt
  for attempt in 1 2 3; do
    code=0
    docker run --rm -v "$work/cache:/root/.cache" "$@" || code=$?
    case $code in 0 | 10) return ;; esac
    [ "$attempt" = 3 ] || sleep "${RETRY_DELAY:-20}"
  done
  error "Chưa quét được image" "Trivy lỗi (mã $code) sau 3 lần thử, thường vì mạng hoặc kho dữ liệu lỗ hổng không trả lời. Đây không phải là phát hiện lỗ hổng. Chạy lại job này."
  exit 3
}

# Trivy đưa TRIVY_USERNAME và TRIVY_PASSWORD cho mọi registry nó hỏi, nên tải kho lỗ hổng riêng, không có token.
# Khi có token thì không tải kho nào. Image có file Java thì Trivy sẽ báo lỗi vì thiếu kho Java; server không có.
echo "== Tải kho lỗ hổng"
run "$trivy" image --download-db-only --no-progress

found=false
for platform in linux/amd64 linux/arm64; do
  echo "== $platform"
  run -e TRIVY_USERNAME -e TRIVY_PASSWORD -v "$work/ignore:/ignore:ro" "$trivy" image \
    --skip-db-update --skip-java-db-update --skip-check-update --skip-version-check \
    --image-src remote --platform "$platform" --scanners vuln --severity HIGH,CRITICAL \
    --ignore-unfixed --ignorefile /ignore --no-progress --exit-code 10 "$image"
  if [ "$code" = 10 ]; then found=true; fi
done

if [ "$found" = true ]; then
  error "Image có lỗ hổng đã có bản vá" "Image này không được triển khai. Nâng thư viện hoặc image gốc theo bảng trong log; chưa sửa được ngay thì xem .github/vuln-ignore.txt."
  exit 1
fi
notice "Không có lỗ hổng HIGH, CRITICAL đã có bản vá" "Đã quét amd64 và arm64 của $image"
