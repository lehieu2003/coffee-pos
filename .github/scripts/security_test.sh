#!/usr/bin/env bash
# Test các script quét bảo mật, với docker và govulncheck giả.
set -euo pipefail

scripts=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GITHUB_STEP_SUMMARY
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export RETRY_DELAY=0 VULN_IGNORE=$tmp/ignore FAKE_DIR=$tmp
failed=0

# expect <tên> <mã thoát> <chuỗi phải có> <lệnh...>. Đầu ra nằm ở $tmp/out.
expect() {
  local name=$1 want=$2 text=$3 code=0
  shift 3
  "$@" >"$tmp/out" 2>&1 || code=$?
  if [ "$code" = "$want" ] && grep -qF -- "$text" "$tmp/out"; then
    echo "ok    $name"
  else
    echo "FAIL  $name: thoát $code, cần $want và có [$text]"
    sed 's/^/      /' "$tmp/out"
    failed=1
  fi
}

check() {
  local name=$1
  shift
  if "$@"; then echo "ok    $name"; else echo "FAIL  $name"; failed=1; fi
}

lacks() { ! grep -qF -- "$1" "$2"; }

# day <số ngày>: ngày tính từ hôm nay. GNU, rồi BSD.
day() { date -u -d "$1 days" +%F 2>/dev/null || date -u -v "$1d" +%F; }

# --- vuln-ignore.sh

ignore() { printf '%s\n' "$1" >"$tmp/ignore" && "$scripts/vuln-ignore.sh"; }
expect "dòng còn hạn được dùng" 0 "CVE-2030-1" ignore "CVE-2030-1 $(day +10) chờ bản vá của Debian"
expect "dòng hết hạn không được dùng" 0 "hết hạn" ignore "CVE-2030-1 $(day -1) chờ bản vá"
check "dòng hết hạn không in ra mã" [ -z "$("$scripts/vuln-ignore.sh" 2>/dev/null)" ]
expect "thiếu lý do" 2 "sai định dạng" ignore "CVE-2030-1 $(day +10)"
expect "thiếu hạn" 2 "sai định dạng" ignore "CVE-2030-1 chờ bản vá"
expect "hạn quá 90 ngày" 2 "quá 90 ngày" ignore "CVE-2030-1 $(day +120) chờ bản vá"
expect "mã không hợp lệ" 2 "sai định dạng" ignore "* $(day +10) bỏ qua hết"
check "chú thích và dòng trống" ignore $'# chú thích\n'
check "file thật trong repo hợp lệ" env -u VULN_IGNORE "$scripts/vuln-ignore.sh"

# --- scan-image.sh

fake=$tmp/fake
mkdir -p "$fake"
cat >"$fake/docker" <<'FAKE'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_DIR/calls"
for arg in "$@"; do
  case $arg in *:/ignore:ro) cp "${arg%%:*}" "$FAKE_DIR/trivyignore" ;; esac
done
case " $* " in
  *" --download-db-only "*) exit "${FAKE_DB_CODE:-0}" ;;
  *" stdin "*)
    cat >"$FAKE_DIR/messages"
    for arg in "$@"; do
      case $arg in *:/report) printf '%s\n' "${FAKE_REPORT:-[]}" >"${arg%:/report}/messages.json" ;; esac
    done
    printf '%s\n' "${FAKE_STDIN_OUT:-INF scanned ~100 bytes (100 bytes) in 1ms}"
    exit "${FAKE_STDIN_CODE:-0}"
    ;;
esac
printf '%s\n' "${FAKE_OUT:-INF 11 commits scanned.}"
exit "$FAKE_CODE"
FAKE
chmod +x "$fake/docker"
digest=sha256:$(printf 'a%.0s' {1..64})
scan() {
  rm -f "$tmp/calls"
  env PATH="$fake:$PATH" FAKE_CODE="$1" "$scripts/scan-image.sh" "$2"
}
printf 'CVE-2030-1 %s chờ bản vá\n' "$(day +10)" >"$tmp/ignore"
expect "image sạch" 0 "Không có lỗ hổng" scan 0 "ghcr.io/o/server@$digest"
check "quét cả hai kiến trúc" [ "$(grep -c -e '--platform linux/a[mr][dm]64' "$tmp/calls")" = 2 ]
check "quét đúng digest" [ "$(grep -c "ghcr.io/o/server@$digest\$" "$tmp/calls")" = 2 ]
check "tải kho lỗ hổng một lần, trước khi quét" [ "$(grep -n -e '--download-db-only' "$tmp/calls" | cut -d: -f1)" = 1 ]
check "không đưa token cho nơi chứa kho lỗ hổng" [ "$(grep -e '--download-db-only' "$tmp/calls" | grep -c TRIVY_)" = 0 ]
check "lúc có token thì không tải kho nào" [ "$(grep -e TRIVY_PASSWORD "$tmp/calls" |
  grep -e ' --skip-db-update ' | grep -e ' --skip-java-db-update ' | grep -c -e ' --skip-check-update ')" = 2 ]
check "chỉ chặn lỗi đã có bản vá" grep -q -e '--ignore-unfixed' "$tmp/calls"
check "chuyển danh sách bỏ qua cho Trivy" grep -qx CVE-2030-1 "$tmp/trivyignore"
expect "có lỗ hổng" 1 "Image có lỗ hổng" scan 10 "ghcr.io/o/server@$digest"
expect "Trivy lỗi không bị coi là lỗ hổng" 3 "Chưa quét được" scan 1 "ghcr.io/o/server@$digest"
check "thử quét lại ba lần" [ "$(grep -c -e ' --platform ' "$tmp/calls")" = 3 ]
export FAKE_DB_CODE=1
expect "không tải được kho lỗ hổng" 3 "Chưa quét được" scan 0 "ghcr.io/o/server@$digest"
check "thử tải lại ba lần và không quét" [ "$(grep -c -e '--download-db-only' "$tmp/calls")/$(wc -l <"$tmp/calls" | xargs)" = 3/3 ]
unset FAKE_DB_CODE
expect "không quét image theo tag" 2 "sha256" scan 0 ghcr.io/o/server:latest
printf 'CVE-2030-1\n' >"$tmp/ignore"
expect "danh sách bỏ qua hỏng thì dừng" 2 "sai định dạng" scan 0 "ghcr.io/o/server@$digest"
: >"$tmp/ignore"

# --- govulncheck.sh

cat >"$fake/govulncheck" <<'FAKE'
#!/usr/bin/env bash
echo "$GOOS" >>"$FAKE_DIR/goos"
cat "$FAKE_DIR/findings"
exit "$FAKE_CODE"
FAKE
chmod +x "$fake/govulncheck"
# finding <mã> <bản vá> <hàm>
finding() {
  jq -n --arg id "$1" --arg fixed "$2" --arg fn "$3" '{finding: ({osv: $id, trace: [{module: "example.com/m",
    version: "v1.0.0", package: "example.com/m"} + (if $fn == "" then {} else {function: $fn} end)]} +
    (if $fixed == "" then {} else {fixed_version: $fixed} end))}'
}
vuln() {
  local code=$1
  shift
  "$@" >"$tmp/findings"
  rm -f "$tmp/goos"
  env GOVULNCHECK="$fake/govulncheck" FAKE_CODE="$code" "$scripts/govulncheck.sh" server
}
expect "không có lỗ hổng" 0 "Không có lỗ hổng" vuln 0 jq -n '{config: {}}'
expect "gọi đến hàm có lỗ hổng" 1 "GO-2030-1" vuln 0 finding GO-2030-1 v1.0.1 Run
check "nói bản đã vá" grep -q v1.0.1 "$tmp/out"
expect "code không gọi đến" 0 "Không có lỗ hổng" vuln 0 finding GO-2030-1 v1.0.1 ""
expect "chưa có bản vá thì chỉ cảnh báo" 0 "chưa có bản vá" vuln 0 finding GO-2030-1 "" Run
expect "không quét được" 3 "Chưa quét được" vuln 1 true
printf 'GO-2030-1 %s chờ thư viện khác\n' "$(day +10)" >"$tmp/ignore"
expect "bỏ qua có thời hạn" 0 "Không có lỗ hổng" vuln 0 finding GO-2030-1 v1.0.1 Run
expect "chỉ bỏ qua đúng mã đó" 1 "GO-2030-12" vuln 0 finding GO-2030-12 v1.0.1 Run
: >"$tmp/ignore"
expect "module không tồn tại" 2 "không có module" env GOVULNCHECK=true "$scripts/govulncheck.sh" khong-co

# --- gitleaks.sh

git init -q -b main "$tmp/repo"
git -C "$tmp/repo" -c user.name=t -c user.email=t@example.com commit -q --allow-empty -m "message thứ nhất"
first=$(git -C "$tmp/repo" rev-parse HEAD)
git -C "$tmp/repo" -c user.name=t -c user.email=t@example.com commit -q --allow-empty -m "message thứ hai"
git -C "$tmp/repo" -c user.name=t -c user.email=t@example.com commit-tree -m "message ở nhánh khác" "HEAD^{tree}" >"$tmp/side"
git -C "$tmp/repo" branch side "$(cat "$tmp/side")"
git clone -q --depth 1 "file://$tmp/repo" "$tmp/shallow"
leaks() { (cd "$2" && env PATH="$fake:$PATH" FAKE_CODE="$1" "$scripts/gitleaks.sh"); }
expect "lịch sử sạch" 0 "Không có bí mật" leaks 0 "$tmp/repo"
check "che bí mật trong log" grep -q -e '--redact' "$tmp/calls"
check "quét message của mọi commit trong nhánh" [ "$(grep -c 'message thứ' "$tmp/messages")" = 2 ]
check "nhánh khác không tính khi RANGE là HEAD" lacks "nhánh khác" "$tmp/messages"
expect "có bí mật" 1 "đổi bí mật đó" leaks 10 "$tmp/repo"
export RANGE=--all
expect "RANGE áp dụng cho cả message" 0 "Không có bí mật" leaks 0 "$tmp/repo"
check "--all quét message của mọi nhánh" grep -q "nhánh khác" "$tmp/messages"
export RANGE=khong-co
expect "không đọc được message thì không phải là sạch" 3 "Chưa quét được" leaks 0 "$tmp/repo"
unset RANGE
# Ở chế độ stdin, gitleaks không in số dòng và Fingerprint; chúng chỉ có trong báo cáo JSON.
export FAKE_STDIN_CODE=10 FAKE_REPORT='[{"StartLine": 2, "Fingerprint": ":luat:2"}]'
expect "có bí mật trong message" 1 "đổi bí mật đó" leaks 0 "$tmp/repo"
check "nói commit nào và Fingerprint" grep -q "$first.*Fingerprint: :luat:2" "$tmp/out"
unset FAKE_REPORT
export FAKE_STDIN_CODE=1
expect "gitleaks lỗi khi quét message" 3 "Chưa quét được" leaks 0 "$tmp/repo"
export FAKE_STDIN_CODE=0 FAKE_STDIN_OUT="INF scanned ~0 bytes (0) in 1ms"
expect "message rỗng thì không phải là sạch" 3 "Chưa quét được" leaks 0 "$tmp/repo"
unset FAKE_STDIN_CODE FAKE_STDIN_OUT
expect "gitleaks lỗi" 3 "Chưa quét được" leaks 1 "$tmp/repo"
export FAKE_OUT="INF 0 commits scanned."
expect "không đọc được commit nào thì không phải là sạch" 3 "Chưa quét được" leaks 0 "$tmp/repo"
export FAKE_OUT=$'ERR error="stderr is not empty"\nINF 5 commits scanned.'
expect "git lỗi giữa chừng thì không phải là sạch" 3 "Chưa quét được" leaks 0 "$tmp/repo"
unset FAKE_OUT
expect "thiếu lịch sử" 2 "fetch-depth: 0" leaks 0 "$tmp/shallow"

exit "$failed"
