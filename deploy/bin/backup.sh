#!/usr/bin/env bash
# Sao lưu database của môi trường COFFEE_ENV: pg_dump, kiểm tra, mã hóa bằng age, gửi đến BACKUP_TARGET.
# Cách dùng: COFFEE_ENV=staging backup.sh
#
# Bản quá 30 ngày chỉ bị xóa sau khi bản mới đã nằm ở đích.
# Mã thoát: 0 đã có bản mới ở đích, 1 thất bại, 2 cấu hình sai.
set -euo pipefail
# shellcheck source=deploy/bin/common.sh
. "$(dirname "$0")/common.sh"

# rclone <tham số...>: thư mục tạm là /backup, đích là remote "target".
# Bí mật truyền qua môi trường, không nằm trên dòng lệnh.
rclone() (
  RCLONE_CONFIG_TARGET_ENDPOINT=$(setting BACKUP_S3_ENDPOINT)
  RCLONE_CONFIG_TARGET_REGION=$(setting BACKUP_S3_REGION)
  RCLONE_CONFIG_TARGET_ACCESS_KEY_ID=$(setting BACKUP_S3_ACCESS_KEY_ID)
  RCLONE_CONFIG_TARGET_SECRET_ACCESS_KEY=$(setting BACKUP_S3_SECRET_ACCESS_KEY)
  export RCLONE_CONFIG_TARGET_ENDPOINT RCLONE_CONFIG_TARGET_REGION
  export RCLONE_CONFIG_TARGET_ACCESS_KEY_ID RCLONE_CONFIG_TARGET_SECRET_ACCESS_KEY
  docker run --rm -v "$work:/backup:ro" \
    -e RCLONE_CONFIG_TARGET_TYPE=s3 -e RCLONE_CONFIG_TARGET_PROVIDER=Other \
    -e RCLONE_CONFIG_TARGET_NO_CHECK_BUCKET=true \
    -e RCLONE_CONFIG_TARGET_ENDPOINT -e RCLONE_CONFIG_TARGET_REGION \
    -e RCLONE_CONFIG_TARGET_ACCESS_KEY_ID -e RCLONE_CONFIG_TARGET_SECRET_ACCESS_KEY \
    "$rclone_image" --config "" --log-level ERROR --contimeout 15s "$@" </dev/null
)

upload_s3() {
  local size
  rclone copyto "/backup/$name" "$remote/$name" || return 1
  size=$(rclone lsf --format s "$remote/$name") || return 1
  [ "$size" = "$(wc -c <"$work/$name" | tr -d ' ')" ]
}

upload_directory() {
  mkdir -p "$target" || return 1
  if cp "$work/$name" "$target/$name.partial" && cmp -s "$work/$name" "$target/$name.partial" &&
    mv "$target/$name.partial" "$target/$name"; then
    return 0
  fi
  rm -f "${target:?}/${name:?}.partial"
  return 1
}

main() {
  local digits='[0-9][0-9][0-9][0-9]' name old remote=''
  [ $# = 0 ] || die 2 "backup.sh không nhận tham số"
  load_env
  load_backup_config
  take_lock

  make_work_dir
  trap 'rm -rf "${work:?}"' EXIT
  trap 'exit 1' HUP INT TERM

  compose exec -T postgres pg_dump -U coffee -Fc coffee >"$work/plain.dump" </dev/null || die 1 "pg_dump thất bại"
  check_dump "$work/plain.dump" || die 1 "bản sao lưu hỏng hoặc không có bảng nào"

  name=coffee-pos-$COFFEE_ENV-$(date -u +%Y%m%dT%H%M%SZ).dump.age
  age -r "$recipient" -o "$work/$name" "$work/plain.dump" || die 1 "mã hóa thất bại"
  rm -f "${work:?}/plain.dump"
  [ "$(head -c 21 "$work/$name")" = age-encryption.org/v1 ] || die 1 "file mã hóa không hợp lệ"

  # Chỉ khớp bản sao lưu của đúng môi trường này.
  old="coffee-pos-$COFFEE_ENV-${digits}${digits}T${digits}[0-9][0-9]Z.dump.age"
  if [[ $target == s3://* ]]; then
    remote=target:${target#s3://}
    remote=${remote%/}
    upload_s3 || die 1 "không gửi được bản sao lưu lên $target; giữ nguyên các bản cũ"
    # Khóa S3 có thể không được phép xóa; khi đó bucket phải tự xóa bản cũ.
    rclone delete --max-depth 1 --use-server-modtime --min-age 30d --include "/$old" "$remote" ||
      say "Cảnh báo: không xóa được bản quá 30 ngày."
  else
    upload_directory || die 1 "không ghi được bản sao lưu vào $target; giữ nguyên các bản cũ"
    find "$target" -maxdepth 1 -type f -name "$old" -mtime +30 -exec rm -f {} + ||
      say "Cảnh báo: không xóa được bản quá 30 ngày."
  fi
  say "Đã sao lưu: $target/$name"
}

main "$@"
