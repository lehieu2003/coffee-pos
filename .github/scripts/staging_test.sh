#!/usr/bin/env bash
# Test các script mà staging.yml dùng để triển khai, với ssh, gh và curl giả.
set -euo pipefail

scripts=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GITHUB_STEP_SUMMARY GITHUB_OUTPUT
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.com
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.com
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

# check <tên> <lệnh...>
check() {
  local name=$1
  shift
  if "$@"; then echo "ok    $name"; else echo "FAIL  $name"; failed=1; fi
}

lacks() { ! grep -qF -- "$1" "$2"; }

fake=$tmp/fake
mkdir -p "$fake"

# --- superseded.sh: chỉ triển khai khi chưa có commit mới hơn qua CI

cat >"$fake/gh" <<'FAKE'
#!/usr/bin/env bash
[ -f "$FAKE_GH" ] || { echo "HTTP 503" >&2; exit 1; }
printf '%s\n' "$*" >"$FAKE_GH.args"
cat "$FAKE_GH"
FAKE
chmod +x "$fake/gh"

git init -q -b main "$tmp/origin"
commit() { git -C "$tmp/origin" commit -q --allow-empty -m "$1" && git -C "$tmp/origin" rev-parse HEAD; }
a=$(commit a)
b=$(commit b)
git clone -q "$tmp/origin" "$tmp/clone"
# Commit này được merge sau khi checkout.
c=$(commit c)
git -C "$tmp/origin" checkout -q -b other "$a"
other=$(commit other)
git -C "$tmp/origin" checkout -q main

superseded() {
  (cd "$tmp/clone" && PATH="$fake:$PATH" FAKE_GH="$tmp/runs" GITHUB_REPOSITORY=o/r "$scripts/superseded.sh" "$1")
}
printf '%s\n' "$b" "$a" >"$tmp/runs"
expect "commit mới nhất đã qua CI thì triển khai" 0 "superseded=false" superseded "$b"
expect "commit cũ hơn bị bỏ qua" 0 "superseded=true" superseded "$a"
check "chỉ hỏi lượt push vào main đã thành công" grep -q 'branch=main&event=push&status=success' "$tmp/runs.args"
printf '%s\n' "$c" "$b" >"$tmp/runs"
expect "nhận ra commit merge sau khi checkout" 0 "superseded=true" superseded "$b"
printf '%s\n' "$other" "$b" >"$tmp/runs"
expect "commit ngoài main không tính" 0 "superseded=false" superseded "$b"
expect "không triển khai commit ngoài main" 1 "không nằm trên main" superseded "$other"
rm "$tmp/runs"
expect "GitHub không trả lời thì không triển khai" 1 "Không hỏi được GitHub" superseded "$b"

# --- deploy-over-ssh.sh

cat >"$fake/ssh" <<'FAKE'
#!/usr/bin/env bash
printf '%s\n' "$@" >"$FAKE_DIR/args"
while [ $# -gt 0 ]; do
  case $1 in
    -E) printf '%s\n' "${FAKE_SSH_ERROR:-}" >"$2" ;;
    -i) cp "$2" "$FAKE_DIR/key"; ls -l "$2" | cut -c1-10 >"$FAKE_DIR/key-mode" ;;
    UserKnownHostsFile=*) cp "${1#*=}" "$FAKE_DIR/known_hosts" ;;
  esac
  shift
done
echo "::error::từ máy chủ"
echo "Lỗi: chi tiết của deploy.sh" >&2
# Đứng giữa chừng cho đến khi test cho đi tiếp, tối đa 10 giây.
for ((i = 0; i < 100; i++)); do [ -e "${FAKE_SSH_HOLD:-/nonexistent}" ] || break; sleep 0.1; done
exit "${FAKE_SSH_CODE:-0}"
FAKE
chmod +x "$fake/ssh"

digest=sha256:$(printf 'a%.0s' {1..64})
export FAKE_DIR=$tmp
ssh_deploy() {
  env PATH="$fake:$PATH" IMAGE="ghcr.io/o/server@$digest" SSH_HOST=203.0.113.10 SSH_USER=deploy \
    SSH_KEY="KHOA-BI-MAT" KNOWN_HOSTS="203.0.113.10 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" \
    "$@" "$scripts/deploy-over-ssh.sh"
}
expect "mã 0 là đã triển khai" 0 "Đã triển khai" ssh_deploy
check "lệnh gửi đi đúng một chuỗi image@digest" [ "$(tail -n 1 "$tmp/args")" = "ghcr.io/o/server@$digest" ]
check "chỉ có một tham số sau máy chủ" [ "$(tail -n 2 "$tmp/args" | head -n 1)" = "deploy@203.0.113.10" ]
check "luôn kiểm tra khóa máy chủ" grep -qx 'StrictHostKeyChecking=yes' "$tmp/args"
check "không dùng cấu hình ssh khác" grep -qx '/dev/null' "$tmp/args"
check "file khóa chỉ chủ sở hữu đọc được" grep -q '^-rw-------' "$tmp/key-mode"
check "đầu ra của máy chủ không thành lệnh của runner" [ "$(grep -c '^ *::error::từ' "$tmp/out")" = 0 ]
expect "in thông báo của deploy.sh" 0 "| Lỗi: chi tiết của deploy.sh" ssh_deploy
# Job bị ngắt giữa chừng thì log phải có mọi dòng đã nhận.
: >"$tmp/hold"
ssh_deploy FAKE_SSH_HOLD="$tmp/hold" >"$tmp/live" 2>&1 &
for ((i = 0; i < 50; i++)); do grep -q 'chi tiết của deploy.sh' "$tmp/live" && break; sleep 0.1; done
check "hiện từng dòng ngay khi deploy.sh còn chạy" grep -qx '| Lỗi: chi tiết của deploy.sh' "$tmp/live"
check "lúc đó lượt triển khai chưa xong" lacks "Đã triển khai" "$tmp/live"
rm "$tmp/hold"
wait
expect "mã 1: bản trước vẫn phục vụ" 1 "bản trước (nếu có) vẫn phục vụ" ssh_deploy FAKE_SSH_CODE=1
expect "mã 2: chưa đổi gì" 1 "Chưa đổi server và database" ssh_deploy FAKE_SSH_CODE=2
expect "mã 3: xử lý ngay" 1 "Không bản nào sẵn sàng" ssh_deploy FAKE_SSH_CODE=3
expect "mã lạ" 1 "mã 127" ssh_deploy FAKE_SSH_CODE=127
expect "sai khóa máy chủ" 1 "STAGING_KNOWN_HOSTS" ssh_deploy FAKE_SSH_CODE=255 \
  FAKE_SSH_ERROR="Host key verification failed."
expect "khóa bị từ chối" 1 "authorized_keys" ssh_deploy FAKE_SSH_CODE=255 \
  FAKE_SSH_ERROR="deploy@203.0.113.10: Permission denied (publickey)."
expect "không kết nối được" 1 "Không kết nối được" ssh_deploy FAKE_SSH_CODE=255 \
  FAKE_SSH_ERROR="ssh: connect to host 203.0.113.10 port 22: Connection refused"
check "lỗi của ssh không lộ máy chủ" lacks 203.0.113.10 "$tmp/out"
expect "mất kết nối giữa chừng" 1 "có thể vẫn đang chạy" ssh_deploy FAKE_SSH_CODE=255 \
  FAKE_SSH_ERROR="Timeout, server 203.0.113.10 not responding."
check "khóa không ra log" lacks KHOA-BI-MAT "$tmp/out"

rm -f "$tmp/args"
expect "thiếu bí mật thì nói tên" 1 "thiếu STAGING_SSH_KEY" ssh_deploy SSH_KEY=
expect "known_hosts không có máy chủ này" 1 "STAGING_KNOWN_HOSTS không có" ssh_deploy \
  KNOWN_HOSTS="example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
expect "image không ghim digest" 1 "image@sha256" ssh_deploy IMAGE=ghcr.io/o/server:latest
expect "image có thêm lệnh" 1 "image@sha256" ssh_deploy IMAGE="ghcr.io/o/server@$digest; id"
expect "máy chủ là tùy chọn của ssh" 1 "STAGING_HOST" ssh_deploy SSH_HOST=-oProxyCommand=id
expect "người dùng là tùy chọn của ssh" 1 "STAGING_USER" ssh_deploy SSH_USER=-oProxyCommand=id
check "cấu hình sai thì chưa gọi ssh" [ ! -e "$tmp/args" ]

# --- smoke-test.sh

cat >"$fake/curl" <<'FAKE'
#!/usr/bin/env bash
echo "curl: không phân giải được pos.example.com" >&2
case ${*: -1} in
  */readyz) [ "$FAKE_READY" = true ] ;;
  */v1/meta) printf '%s' "$FAKE_META" ;;
esac
FAKE
chmod +x "$fake/curl"

smoke() {
  env PATH="$fake:$PATH" SMOKE_TIMEOUT=0 URL=https://pos.example.com COMMIT="$b" \
    FAKE_READY=true FAKE_META="{\"version\":\"$b\"}" "$@" "$scripts/smoke-test.sh"
}
expect "đúng commit và sẵn sàng" 0 "đúng commit" smoke
expect "URL có dấu / ở cuối" 0 "đúng commit" smoke URL=https://pos.example.com/
expect "sai commit" 1 "đang chạy commit khác" smoke FAKE_META="{\"version\":\"$a\"}"
expect "không sẵn sàng" 1 "/readyz" smoke FAKE_READY=false
expect "nói cách quay lại" 1 "staging/previous" smoke FAKE_READY=false
check "không in tên miền" lacks pos.example.com "$tmp/out"
expect "phản hồi không phải JSON" 1 "đang chạy commit khác" smoke FAKE_META="<html>::error::x"
expect "từ chối http" 1 "STAGING_URL" smoke URL=http://pos.example.com
expect "thiếu URL" 1 "STAGING_URL" smoke URL=

exit "$failed"
