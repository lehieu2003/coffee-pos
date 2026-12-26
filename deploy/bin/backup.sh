#!/usr/bin/env bash
# Sao lưu database của môi trường COFFEE_ENV: pg_dump, kiểm tra, mã hóa bằng age, gửi đến BACKUP_TARGET.
# Cách dùng: COFFEE_ENV=staging backup.sh
#
# Sau khi bản mới đã nằm ở đích, bản quá 30 ngày bị xóa, nhưng luôn giữ ít nhất 7 bản mới nhất.
# Kết quả cũng ghi vào $COFFEE_ROOT/$COFFEE_ENV/backup.log.
# Mã thoát: 0 đã có bản mới ở đích, 1 thất bại, 2 cấu hình sai.
set -euo pipefail
# shellcheck source=deploy/bin/common.sh
. "$(dirname "$0")/common.sh"

keep_days=30
keep_count=7
# Tên này giúp tìm và dừng các lệnh còn sót của lượt trước.
app_name=coffee-pos-backup
stop_grace=5

# rclone <tham số...>: thư mục tạm là /backup, đích là remote "target".
# Bí mật truyền qua môi trường, không nằm trên dòng lệnh.
rclone() (
  RCLONE_CONFIG_TARGET_ENDPOINT=$(setting BACKUP_S3_ENDPOINT)
  RCLONE_CONFIG_TARGET_REGION=$(setting BACKUP_S3_REGION)
  RCLONE_CONFIG_TARGET_ACCESS_KEY_ID=$(setting BACKUP_S3_ACCESS_KEY_ID)
  RCLONE_CONFIG_TARGET_SECRET_ACCESS_KEY=$(setting BACKUP_S3_SECRET_ACCESS_KEY)
  export RCLONE_CONFIG_TARGET_ENDPOINT RCLONE_CONFIG_TARGET_REGION
  export RCLONE_CONFIG_TARGET_ACCESS_KEY_ID RCLONE_CONFIG_TARGET_SECRET_ACCESS_KEY
  docker rm -f "$project-rclone" >/dev/null 2>&1 || true
  docker run --rm --name "$project-rclone" -v "$work:/backup:ro" \
    -e RCLONE_CONFIG_TARGET_TYPE=s3 -e RCLONE_CONFIG_TARGET_PROVIDER=Other \
    -e RCLONE_CONFIG_TARGET_NO_CHECK_BUCKET=true \
    -e RCLONE_CONFIG_TARGET_ENDPOINT -e RCLONE_CONFIG_TARGET_REGION \
    -e RCLONE_CONFIG_TARGET_ACCESS_KEY_ID -e RCLONE_CONFIG_TARGET_SECRET_ACCESS_KEY \
    "$rclone_image" --config "" --log-level ERROR --contimeout 15s "$@" </dev/null
)

# In tên các bản sao lưu của đúng môi trường này ở đích, cũ trước. File khác không bao giờ được đụng đến.
list_backups() {
  local names status=0
  if [ -n "$remote" ]; then
    names=$(rclone lsf --files-only "$remote") || status=$?
    # 3 nghĩa là thư mục chưa có.
    [ "$status" = 0 ] || [ "$status" = 3 ] || return 1
  elif [ -d "$target" ]; then
    names=$(cd "$target" && find . -maxdepth 1 -type f) || return 1
  fi
  sed -nE "s#^(\./)?(coffee-pos-$COFFEE_ENV-[0-9]{8}T[0-9]{6}Z(-empty)?\.dump\.age)\$#\2#p" <<<"${names:-}" | sort
}

upload() {
  if [ -n "$remote" ]; then
    rclone copyto "/backup/$name" "$remote/$name" || return 1
    [ "$(rclone lsf --format s "$remote/$name")" = "$(wc -c <"$work/$name" | tr -d ' ')" ]
    return
  fi
  mkdir -p "$target" || return 1
  if cp "$work/$name" "$target/$name.partial" && cmp -s "$work/$name" "$target/$name.partial" &&
    mv "$target/$name.partial" "$target/$name"; then
    return 0
  fi
  rm -f "${target:?}/${name:?}.partial"
  return 1
}

# Xóa bản quá hạn, trừ các bản mới nhất. Tuổi tính theo giờ trong tên file.
# Bản trống không được tính là bản mới nhất. Bản có giờ ở tương lai cũng vậy, và không bị xóa: đồng hồ của máy đã
# sai lúc đó hoặc đang sai lúc này.
delete_expired() {
  local cutoff now prefix=coffee-pos-$COFFEE_ENV- old
  # GNU, rồi BSD.
  cutoff=$(date -u -d "$keep_days days ago" +%Y%m%dT%H%M%SZ 2>/dev/null ||
    date -u -v "-${keep_days}d" +%Y%m%dT%H%M%SZ) || return 1
  now=$(date -u +%Y%m%dT%H%M%SZ)
  list_backups >"$work/all" || return 1
  awk -v at="$((${#prefix} + 1))" -v now="$now" 'substr($0, at, 16) > now' "$work/all" >"$work/future" || return 1
  if [ -s "$work/future" ]; then
    step "Cảnh báo: có bản sao lưu với giờ ở tương lai, hãy kiểm tra đồng hồ của máy: $(xargs <"$work/future")"
  fi
  awk -v keep="$keep_count" -v cutoff="$cutoff" -v now="$now" -v at="$((${#prefix} + 1))" '
    { stamp = substr($0, at, 16) }
    stamp > now { next }
    /-empty\.dump\.age$/ { if (stamp < cutoff) print; next }
    { names[++count] = $0 }
    END { for (i = 1; i <= count - keep; i++) if (substr(names[i], at, 16) < cutoff) print names[i] }
  ' "$work/all" >"$work/expired" || return 1
  [ -s "$work/expired" ] || return 0
  if [ -n "$remote" ]; then
    rclone delete --files-from-raw /backup/expired "$remote"
  else
    while IFS= read -r old; do rm -f "${target:?}/${old:?}" || return 1; done <"$work/expired"
  fi
}

# Nhân viên không bao giờ bị xóa, nên database không có nhân viên nào là database mới hoặc đã mất dữ liệu.
count_staff() {
  local table
  table=$(sql coffee "SELECT to_regclass('public.users') IS NOT NULL") || return 1
  if [ "$table" = t ]; then sql coffee "SELECT count(*) FROM users"; else echo 0; fi
}

# pg_dump bị ngắt giữa chừng có thể còn chạy trong container và giữ khóa trên các bảng.
stop_dumps() {
  logged sql postgres "SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity
    WHERE application_name = '$app_name'" || true
}

cleanup() {
  local status=$?
  trap '' HUP INT TERM
  stop_child
  rm -rf "${work:?}"
  if [ "$finished" = false ]; then
    if [ -n "$remote" ]; then run "$query_timeout" docker rm -f "$project-rclone" || true; fi
    stop_dumps
    [ "$status" != 0 ] || status=1
  fi
  exit "$status"
}

main() {
  local name staff suffix=''
  [ $# = 0 ] || die 2 "backup.sh không nhận tham số"
  load_env
  load_backup_config
  take_lock
  start_log backup
  finished=false
  remote=''
  if [[ $target == s3://* ]]; then
    remote=target:${target#s3://}
    remote=${remote%/}
  fi

  make_work_dir
  trap cleanup EXIT
  trap 'exit 1' HUP INT TERM

  stop_dumps
  limit "$dump_timeout" compose exec -T -e "PGAPPNAME=$app_name" postgres \
    pg_dump -U coffee -Fc --lock-wait-timeout=60s coffee >"$work/plain.dump" </dev/null ||
    die 1 "pg_dump thất bại hoặc quá thời hạn"
  check_dump "$work/plain.dump" || die 1 "bản sao lưu hỏng hoặc không có bảng nào"

  # Database mất dữ liệu mà vẫn sao lưu đều thì các bản trống sẽ dần thay hết bản tốt.
  staff=$(count_staff) || die 1 "không đọc được database"
  if [ "$staff" = 0 ]; then
    suffix=-empty
    limit "$pull_timeout" list_backups >"$work/all" || die 1 "không đọc được danh sách bản sao lưu ở $target"
    if grep -qv -e '-empty\.dump\.age$' "$work/all"; then
      die 1 "database không có nhân viên nào, nhưng ở $target có bản sao lưu có dữ liệu. Khôi phục bằng restore.sh; nếu đây là hệ thống mới thì dùng BACKUP_TARGET khác"
    fi
  fi

  name=coffee-pos-$COFFEE_ENV-$(date -u +%Y%m%dT%H%M%SZ)$suffix.dump.age
  limit "$dump_timeout" age -r "$recipient" -o "$work/$name" "$work/plain.dump" || die 1 "mã hóa thất bại"
  rm -f "${work:?}/plain.dump"
  [ "$(head -c 21 "$work/$name")" = age-encryption.org/v1 ] || die 1 "file mã hóa không hợp lệ"

  limit "$transfer_timeout" upload || die 1 "không gửi được bản sao lưu đến $target; giữ nguyên các bản cũ"
  # Khóa S3 có thể không được phép xóa; khi đó bucket phải tự xóa bản cũ.
  limit "$pull_timeout" delete_expired || step "Cảnh báo: không xóa được bản quá $keep_days ngày"
  finished=true
  step "Đã sao lưu: $target/$name"
}

main "$@"
