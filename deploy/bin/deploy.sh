#!/usr/bin/env bash
# Triển khai một image của server vào môi trường COFFEE_ENV.
# Cách dùng: COFFEE_ENV=staging deploy.sh <image>@sha256:<64 ký tự hex>
#
# Mã thoát:
#   0  bản mới đã sẵn sàng
#   1  không triển khai được; bản trước vẫn phục vụ hoặc đã được đưa trở lại
#   2  tham số hoặc cấu hình sai, chưa đổi gì
#   3  bản mới lỗi và bản trước cũng không sẵn sàng; cần người xử lý ngay
#
# Được gọi qua khóa SSH giới hạn lệnh, nên tham số là dữ liệu không tin cậy, và kết quả in ra có thể
# nằm trong log công khai của CI. Chi tiết chỉ ghi vào $COFFEE_ROOT/$COFFEE_ENV/deploy.log.
set -euo pipefail
# shellcheck source=deploy/bin/common.sh
. "$(dirname "$0")/common.sh"

# Image đúng tên đã cấu hình và ghim theo digest.
valid_image() {
  local repo digest hex='^[0-9a-f]{64}$'
  repo=$(setting SERVER_IMAGE_REPO)
  [ -n "$repo" ] || die 2 "thiếu SERVER_IMAGE_REPO"
  [[ $1 == "$repo@sha256:"* ]] || return 1
  digest=${1#"$repo@sha256:"}
  [[ $digest =~ $hex ]]
}

step() {
  say "$1"
  printf '\n== %s %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" >>"$state/deploy.log"
}

logged() { "$@" >>"$state/deploy.log" 2>&1 </dev/null; }

# Ghi file trọn vẹn hoặc không đổi gì.
save() {
  printf '%s\n' "$2" >"$state/$1.new"
  mv "$state/$1.new" "$state/$1"
}

# discard <image>: xóa image không còn dùng để không đầy ổ đĩa.
discard() {
  if [ -n "$1" ] && [ "$1" != "$(current_image)" ] && [ "$1" != "$(cat "$state/previous" 2>/dev/null)" ]; then
    logged docker image rm "$1" || true
  fi
}

# Dừng khi server chưa bị đụng đến.
abort() {
  discard "$image"
  die 1 "$1; bản đang chạy không đổi. Chi tiết trong deploy.log trên máy chủ"
}

start_server() { logged compose up -d --no-deps server && wait_ready; }

roll_back() {
  local failed_image=$image
  logged compose logs --no-color --tail 200 server || true
  if [ -z "$running" ]; then
    logged compose rm -sf server || true
    discard "$failed_image"
    die 1 "bản mới không sẵn sàng và chưa có bản trước để quay lại"
  fi
  step "Bản mới không sẵn sàng, quay lại bản trước"
  image=$running
  start_server || die 3 "bản trước cũng không sẵn sàng, cần xử lý ngay"
  discard "$failed_image"
  die 1 "bản mới không sẵn sàng, đã quay lại bản trước. Chi tiết trong deploy.log trên máy chủ"
}

main() {
  local tables older
  load_env
  if [ $# != 1 ] || ! valid_image "$1"; then
    die 2 "cần đúng một tham số dạng $(setting SERVER_IMAGE_REPO)@sha256:<64 ký tự hex>"
  fi
  image=$1
  load_backup_config

  # Mất kết nối SSH không được làm dở lượt triển khai.
  trap '' HUP INT TERM PIPE
  take_lock
  running=$(current_image)

  step "Tải $image"
  logged docker pull "$image" || abort "không tải được image"

  step "Kiểm tra database"
  logged compose up -d --wait postgres caddy || abort "PostgreSQL hoặc Caddy không khởi động được"
  tables=$(count_tables 2>>"$state/deploy.log") || abort "không đọc được database"
  if [ "$tables" != 0 ]; then
    step "Sao lưu"
    logged "$deploy_dir/bin/backup.sh" || abort "sao lưu thất bại"
  fi

  # Migration tương thích với bản liền trước, nên bản trước vẫn phục vụ trong lúc này và sau khi quay lại.
  step "Chạy migration"
  logged compose run --rm --no-deps -T server migrate || abort "migration thất bại"

  step "Đổi sang bản mới"
  start_server || roll_back

  if [ "$running" != "$image" ]; then
    older=$(cat "$state/previous" 2>/dev/null || true)
    if [ -n "$running" ]; then save previous "$running"; fi
    save current "$image"
    discard "$older"
  fi
  step "Đã triển khai $image"
}

main "$@"
