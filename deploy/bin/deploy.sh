#!/usr/bin/env bash
# Triển khai một image của server vào môi trường COFFEE_ENV.
# Cách dùng: COFFEE_ENV=staging deploy.sh <image>@sha256:<64 ký tự hex>
#
# Mã thoát:
#   0  bản mới đã sẵn sàng
#   1  không triển khai được; bản trước (nếu có) vẫn phục vụ hoặc đã được đưa trở lại
#   2  tham số, cấu hình hoặc dữ liệu không phù hợp; chưa đổi server và database
#   3  không bản nào sẵn sàng; cần người xử lý ngay
#
# HUP, INT và TERM dừng được script cho đến bước "Đổi sang bản mới"; từ đó script chạy đến cùng.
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

# Ghi sẵn trạng thái mới trước khi đổi image. Sau đó chỉ còn đổi tên file, làm được cả khi đầy ổ đĩa.
prepare_state() {
  printf '%s\n' "$running" >"$state/previous.new" && printf '%s\n' "$image" >"$state/current.new" &&
    [ "$(cat "$state/previous.new")" = "$running" ] && [ "$(cat "$state/current.new")" = "$image" ]
}

save_state() {
  if [ -n "$running" ]; then mv -f "$state/previous.new" "$state/previous" || return 1; fi
  mv -f "$state/current.new" "$state/current"
}

# discard <image>: xóa image không còn dùng để không đầy ổ đĩa.
discard() {
  if [ -n "$1" ] && [ "$1" != "$(current_image)" ] && [ "$1" != "$(cat "$state/previous" 2>/dev/null)" ]; then
    run "$query_timeout" docker image rm "$1" || true
  fi
}

# Dừng khi server chưa bị đụng đến.
abort() {
  local effect="bản đang chạy không đổi"
  if [ -z "$running" ]; then effect="chưa có bản nào đang chạy"; fi
  discard "$image"
  die 1 "$1; $effect. Chi tiết trong deploy.log trên máy chủ"
}

interrupted() {
  trap '' HUP INT TERM
  stop_child
  stop_migrations
  abort "bị dừng trước khi đổi bản"
}

# roll_back <lý do>
roll_back() {
  local failed_image=$image
  run "$query_timeout" compose logs --no-color --tail 200 server || true
  if [ -z "$running" ]; then
    run "$up_timeout" compose rm -sf server || true
    discard "$failed_image"
    die 1 "$1; chưa có bản trước để quay lại"
  fi
  step "Quay lại bản trước vì $1"
  image=$running
  start_server || die 3 "$1, và bản trước cũng không sẵn sàng; cần xử lý ngay"
  discard "$failed_image"
  die 1 "$1; đã quay lại bản trước. Chi tiết trong deploy.log trên máy chủ"
}

backup_database() {
  # backup.sh cần thời gian để dừng các lệnh của nó và xóa bản chưa mã hóa.
  local tables stop_grace=100
  tables=$(count_tables 2>>"$log") || abort "không đọc được database"
  if [ "$tables" != 0 ]; then
    step "Sao lưu"
    run $((2 * (dump_timeout + transfer_timeout))) "$deploy_dir/bin/backup.sh" || abort "sao lưu thất bại"
  elif [ -n "$running" ]; then
    # Migrate lúc này sẽ tạo một quán trống và che mất việc dữ liệu đã biến mất.
    discard "$image"
    die 2 "đã từng triển khai nhưng database không có bảng nào. Khôi phục bằng restore.sh trước; nếu thật sự muốn bắt đầu lại từ đầu thì xóa file $state/current"
  fi
}

main() {
  local older backed_up=false
  load_env
  if [ $# != 1 ] || ! valid_image "$1"; then
    die 2 "cần đúng một tham số dạng $(setting SERVER_IMAGE_REPO)@sha256:<64 ký tự hex>"
  fi
  image=$1
  load_backup_config

  take_lock
  start_log deploy
  running=$(current_image)
  trap interrupted HUP INT TERM
  check_compose

  step "Tải $image"
  run "$pull_timeout" docker pull "$image" || abort "không tải được image"

  # Lệnh up có thể thay container PostgreSQL khi cấu hình đổi, nên sao lưu trước nếu được.
  if postgres_running; then
    backup_database
    backed_up=true
  fi
  step "Khởi động database"
  if ! run "$pull_timeout" compose up -d --wait postgres caddy; then
    if [ -n "$running" ] && ! READY_TIMEOUT=10 wait_ready; then
      die 3 "PostgreSQL hoặc Caddy không khởi động được và server không phục vụ; cần xử lý ngay"
    fi
    abort "PostgreSQL hoặc Caddy không khởi động được"
  fi
  if [ "$backed_up" = false ]; then backup_database; fi
  # restore.sh bị kill -9 thì để lại database tạm.
  logged sql postgres "DROP DATABASE IF EXISTS coffee_restore WITH (FORCE)" || true

  # Migration tương thích với bản liền trước, nên bản trước vẫn phục vụ trong lúc này và sau khi quay lại.
  step "Chạy migration"
  migrate coffee || abort "migration thất bại"

  if [ "$running" != "$image" ]; then
    prepare_state 2>/dev/null || abort "không ghi được vào thư mục trạng thái"
  fi
  # Từ đây server ngừng phục vụ trong chốc lát, nên không gì được ngắt script.
  trap '' HUP INT TERM
  step "Đổi sang bản mới"
  start_server || roll_back "bản mới không sẵn sàng"

  if [ "$running" != "$image" ]; then
    older=$(cat "$state/previous" 2>/dev/null || true)
    save_state 2>/dev/null || roll_back "không lưu được trạng thái"
    discard "$older"
  fi
  step "Đã triển khai $image"
}

main "$@"
