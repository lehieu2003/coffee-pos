#!/usr/bin/env bash
# Khôi phục database của môi trường COFFEE_ENV từ bản sao lưu.
# Cách dùng: COFFEE_ENV=staging restore.sh [--confirm-overwrite] [--identity <khóa age>] <file | ->
#
# "-" đọc từ stdin. Nên giải mã ở máy giữ khóa rồi chuyển qua SSH, để khóa không nằm trên VPS:
#   age -d -i khoa.txt ban-sao-luu.dump.age | ssh ... restore.sh -
# --confirm-overwrite  bắt buộc khi database đang có bảng. Database cũ được đổi tên, không bị xóa.
#
# Bản sao lưu được khôi phục vào database riêng, xong mới đổi tên, nên bản hỏng không đụng đến dữ liệu.
# Từ lúc dừng server, script chạy đến cùng dù SSH rớt; kết quả nằm trong $COFFEE_ROOT/$COFFEE_ENV/restore.log.
# Mã thoát: 0 đã khôi phục, 1 thất bại, 2 tham số hoặc cấu hình sai.
set -euo pipefail
# shellcheck source=deploy/bin/common.sh
. "$(dirname "$0")/common.sh"

usage="cách dùng: restore.sh [--confirm-overwrite] [--identity <khóa age>] <file | ->"

# Dựa vào finished và server_stopped, vì $? có thể là 0 khi script bị ngắt.
cleanup() {
  local status=$?
  trap '' HUP INT TERM
  stop_child
  rm -rf "${work:?}"
  if [ "$finished" = false ]; then
    [ "$status" != 0 ] || status=1
    stop_migrations
    if postgres_running; then
      logged sql postgres "DROP DATABASE IF EXISTS coffee_restore WITH (FORCE)" || true
    fi
    if [ "$server_stopped" = true ]; then start_server || true; fi
  fi
  exit "$status"
}

main() {
  local confirm=false identity='' source='' tables kept rename=''
  while [ $# -gt 0 ]; do
    case $1 in
      --confirm-overwrite) confirm=true ;;
      --identity)
        [ $# -ge 2 ] || die 2 "$usage"
        identity=$2
        shift
        ;;
      -) source=/dev/stdin ;;
      -*) die 2 "$usage" ;;
      *) source=$1 ;;
    esac
    shift
  done
  [ -n "$source" ] || die 2 "$usage"
  [ "$source" = /dev/stdin ] || [ -r "$source" ] || die 2 "không đọc được $source"
  load_env
  take_lock
  start_log restore
  log_echo=true

  make_work_dir
  finished=false
  server_stopped=false
  trap cleanup EXIT
  trap 'exit 1' HUP INT TERM

  limit "$transfer_timeout" cat "$source" >"$work/input" || die 1 "không đọc được bản sao lưu"
  if [ "$(head -c 21 "$work/input")" = age-encryption.org/v1 ]; then
    [ -n "$identity" ] || die 2 "bản sao lưu đã mã hóa, cần --identity"
    limit "$dump_timeout" age -d -i "$identity" -o "$work/plain.dump" "$work/input" || die 1 "không giải mã được"
  else
    mv "$work/input" "$work/plain.dump"
  fi

  check_compose
  # Không thay container đang chạy: việc đó thuộc về deploy.sh, sau khi sao lưu.
  run "$pull_timeout" compose up -d --wait --no-recreate postgres caddy || die 1 "PostgreSQL hoặc Caddy không khởi động được"
  tables=$(count_tables) || die 1 "không đọc được database"
  if [ "$tables" != 0 ] && [ "$confirm" = false ]; then
    die 1 "database đang có dữ liệu; thêm --confirm-overwrite nếu chắc chắn muốn thay"
  fi
  check_dump "$work/plain.dump" || die 1 "bản sao lưu hỏng hoặc không có bảng nào"

  step "Khôi phục vào database tạm"
  logged sql postgres "DROP DATABASE IF EXISTS coffee_restore WITH (FORCE)"
  logged sql postgres "CREATE DATABASE coffee_restore TEMPLATE template0"
  limit "$transfer_timeout" compose exec -T postgres pg_restore -U coffee -d coffee_restore --exit-on-error <"$work/plain.dump" ||
    die 1 "pg_restore thất bại"
  # Bản sao lưu có thể cũ hơn schema mà bản server đang dùng cần.
  if [ -n "$(current_image)" ]; then
    migrate coffee_restore || die 1 "migration trên bản khôi phục thất bại"
  fi
  kept=coffee_before_$(date -u +%Y%m%d%H%M%S)
  if [ "$(sql postgres "SELECT count(*) FROM pg_database WHERE datname = 'coffee'")" != 0 ]; then
    rename="ALTER DATABASE coffee RENAME TO $kept;"
  fi

  # Từ đây server ngừng phục vụ, nên không gì được ngắt script. PIPE đã được bỏ qua trong common.sh.
  trap '' HUP INT TERM
  step "Đổi sang database đã khôi phục"
  server_stopped=true
  run "$up_timeout" compose stop server || die 1 "không dừng được server; dữ liệu cũ còn nguyên"
  logged sql postgres "SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity
    WHERE datname IN ('coffee', 'coffee_restore')" || die 1 "không ngắt được kết nối; dữ liệu cũ còn nguyên"
  # Một chuỗi -c chạy trong một transaction: đổi cả hai tên hoặc không đổi gì.
  logged sql postgres "$rename ALTER DATABASE coffee_restore RENAME TO coffee" ||
    die 1 "không đổi được tên database; dữ liệu cũ còn nguyên"
  if [ -n "$rename" ]; then step "Database cũ được giữ với tên $kept"; fi

  if [ -n "$(current_image)" ]; then
    start_server || die 1 "đã khôi phục nhưng server không sẵn sàng"
  fi
  finished=true
  step "Đã khôi phục"
}

main "$@"
