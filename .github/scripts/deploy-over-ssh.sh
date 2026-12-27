#!/usr/bin/env bash
# Gửi image đến deploy.sh trên VPS qua khóa SSH chỉ chạy được script đó, rồi đổi mã thoát thành thông báo.
# Biến môi trường: IMAGE, SSH_HOST, SSH_USER, SSH_KEY, KNOWN_HOSTS.
# Log của repo công khai ai cũng đọc được, nên không in máy chủ, kể cả trong lỗi của ssh.
set -euo pipefail
umask 077
# shellcheck source=.github/scripts/report.sh
. "$(dirname "$0")/report.sh"

fail() {
  error "$1" "$2"
  exit 1
}

image_pattern='^[a-z0-9./-]+@sha256:[0-9a-f]{64}$'
host_pattern='^[A-Za-z0-9][A-Za-z0-9.-]*$'
user_pattern='^[a-z_][a-z0-9_-]*$'
setup="Xem docs/runbooks/staging-setup.md."

[[ ${IMAGE:-} =~ $image_pattern ]] || fail "Không triển khai" "Image phải có dạng image@sha256:<digest>."
[ -n "${SSH_KEY:-}" ] || fail "Chưa cấu hình xong" "Environment staging thiếu STAGING_SSH_KEY. $setup"
[ -n "${KNOWN_HOSTS:-}" ] || fail "Chưa cấu hình xong" "Environment staging thiếu STAGING_KNOWN_HOSTS. $setup"
[[ ${SSH_HOST:-} =~ $host_pattern ]] || fail "Chưa cấu hình xong" "STAGING_HOST thiếu hoặc không phải tên máy hay IPv4. $setup"
[[ ${SSH_USER:-} =~ $user_pattern ]] || fail "Chưa cấu hình xong" "STAGING_USER thiếu hoặc không hợp lệ. $setup"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
# Dán bí mật trên Windows có thể thêm ký tự xuống dòng \r.
printf '%s\n' "$SSH_KEY" | tr -d '\r' >"$work/key"
printf '%s\n' "$KNOWN_HOSTS" | tr -d '\r' >"$work/known_hosts"
unset SSH_KEY KNOWN_HOSTS
ssh-keygen -F "$SSH_HOST" -f "$work/known_hosts" >/dev/null 2>&1 ||
  fail "Chưa cấu hình xong" "STAGING_KNOWN_HOSTS không có khóa của máy ghi trong STAGING_HOST. $setup"

# -E đưa lỗi của chính ssh vào file; đầu ra của deploy.sh vẫn hiện. Tiền tố "| " để đầu ra từ máy chủ không
# bao giờ được runner hiểu là lệnh như ::error::. Không dùng sed, vì nó giữ đầu ra đến khi xong, nên job bị
# ngắt là mất log.
prefix_lines() {
  local line
  while IFS= read -r line || [ -n "$line" ]; do printf '| %s\n' "$line"; done
}
code=0
ssh -F /dev/null -E "$work/ssh.log" -T -i "$work/key" \
  -o IdentitiesOnly=yes -o BatchMode=yes -o LogLevel=ERROR \
  -o StrictHostKeyChecking=yes -o UpdateHostKeys=no \
  -o "UserKnownHostsFile=$work/known_hosts" -o GlobalKnownHostsFile=/dev/null \
  -o ConnectTimeout=15 -o ServerAliveInterval=15 -o ServerAliveCountMax=8 \
  "$SSH_USER@$SSH_HOST" "$IMAGE" </dev/null 2>&1 | prefix_lines || code=${PIPESTATUS[0]}

case $code in
  0) notice "Đã triển khai" "Bản mới đã sẵn sàng trên máy chủ." ;;
  1) fail "Triển khai thất bại" "Không triển khai được; bản trước (nếu có) vẫn phục vụ hoặc đã được đưa trở lại. Đọc deploy.log trên VPS, xem docs/runbooks/deploy.md." ;;
  2) fail "Cấu hình trên VPS không phù hợp" "Chưa đổi server và database. Sửa theo dòng Lỗi trong log của bước này rồi chạy lại job." ;;
  3) fail "KHẨN CẤP: staging đang ngừng" "Không bản nào sẵn sàng. Làm ngay theo mục Khi server không lên trong docs/runbooks/deploy.md." ;;
  255)
    if grep -qiE 'host key verification failed|identification has changed' "$work/ssh.log"; then
      fail "Khóa máy chủ không khớp" "Chưa triển khai gì. Nếu vừa cài lại VPS thì cập nhật STAGING_KNOWN_HOSTS; nếu không, có thể có người đứng giữa kết nối, đừng bỏ qua. $setup"
    elif grep -qi 'permission denied\|load key\|invalid format' "$work/ssh.log"; then
      fail "VPS từ chối khóa SSH" "Chưa triển khai gì. Kiểm tra STAGING_SSH_KEY, STAGING_USER và file authorized_keys trên VPS. $setup"
    elif grep -qi 'connect to host\|could not resolve\|banner exchange' "$work/ssh.log"; then
      fail "Không kết nối được VPS" "Chưa triển khai gì. Kiểm tra VPS đang bật, STAGING_HOST và tường lửa cho cổng 22, rồi chạy lại job."
    fi
    fail "Mất kết nối SSH" "Lượt triển khai có thể vẫn đang chạy trên VPS. Đọc deploy.log trên VPS trước khi chạy lại job."
    ;;
  *) fail "Triển khai thất bại" "Máy chủ trả về mã $code. Kiểm tra dòng command= trong authorized_keys. $setup" ;;
esac
