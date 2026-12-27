#!/usr/bin/env bash
# Tìm lỗ hổng mà code của một module thật sự gọi đến. Cách dùng: govulncheck.sh <api|server|desktop>
# Chỉ chặn lỗ hổng đã có bản vá. Bỏ qua có thời hạn: .github/vuln-ignore.txt.
# GOVULNCHECK: tùy chọn, đường dẫn đến công cụ đã cài.
# Mã thoát: 0 sạch, 1 có lỗ hổng, 2 tham số hoặc danh sách bỏ qua sai, 3 chưa quét được.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=.github/scripts/report.sh
. "$here/report.sh"

module=${1:-}
cd "$here/../.."
[ -n "$module" ] && [ -f "$module/go.mod" ] || { echo "không có module '$module'" >&2; exit 2; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
"$here/vuln-ignore.sh" >"$work/ignore" || exit 2

not_scanned() {
  error "Chưa quét được $module" "$1 Đây không phải là phát hiện lỗ hổng. Xem log, rồi chạy lại job này."
  exit 3
}

tool=${GOVULNCHECK:-}
if [ -z "$tool" ]; then
  GOBIN=$work go install golang.org/x/vuln/cmd/govulncheck@v1.11.0 || not_scanned "Không cài được govulncheck."
  tool=$work/govulncheck
fi

# App desktop có code riêng cho từng hệ điều hành.
case $module in desktop) systems="linux darwin windows" ;; *) systems=linux ;; esac
for system in $systems; do
  echo "== $module, $system"
  for attempt in 1 2 3; do
    code=0
    (cd "$module" && CGO_ENABLED=0 GOOS=$system "$tool" -format json ./...) >"$work/$system.json" || code=$?
    if [ "$code" = 0 ]; then break; fi
    [ "$attempt" = 3 ] || sleep "${RETRY_DELAY:-20}"
  done
  [ "$code" = 0 ] || not_scanned "govulncheck lỗi (mã $code) sau 3 lần thử, vì vuln.go.dev không trả lời hoặc code không biên dịch được."
done

# Dạng JSON luôn thoát 0. Lỗ hổng mà code gọi đến là finding có tên hàm ở đầu trace.
# Mỗi dòng: mã, bản đã vá hoặc "-", module.
jq -rs '[.[].finding | select(. != null and .trace[0].function != null)] | unique_by(.osv, .trace[0].module)[]
  | [.osv, (.fixed_version // "-"), .trace[0].module] | @tsv' "$work"/*.json >"$work/found"

blocked=false
while IFS=$'\t' read -r id fixed dependency; do
  if grep -qxF "$id" "$work/ignore"; then
    echo "Bỏ qua có thời hạn: $id"
  elif [ "$fixed" = - ]; then
    warning "$id trong $module" "$dependency có lỗ hổng, chưa có bản vá: https://pkg.go.dev/vuln/$id"
  else
    blocked=true
    error "$id trong $module" "Nâng $dependency lên $fixed trở lên: https://pkg.go.dev/vuln/$id"
  fi
done <"$work/found"
[ "$blocked" = false ] || exit 1
notice "Không có lỗ hổng cần vá trong $module" "govulncheck đã quét xong."
