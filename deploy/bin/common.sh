# shellcheck shell=bash
# Phần dùng chung của deploy.sh, backup.sh và restore.sh. Chỉ để source, không chạy trực tiếp.
#
# COFFEE_ENV    tên môi trường, như staging
# COFFEE_ROOT   mặc định /opt/coffee-pos; trạng thái của môi trường nằm ở $COFFEE_ROOT/$COFFEE_ENV

# Phạm vi ký tự trong regex và thứ tự sắp xếp không phụ thuộc ngôn ngữ của máy.
export LC_ALL=C
umask 077

# SSH rớt thì ghi ra màn hình bị lỗi. Lỗi đó không được làm dừng script giữa chừng.
trap '' PIPE

deploy_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
# shellcheck disable=SC2034 # backup.sh và deploy_test.sh dùng.
rclone_image=rclone/rclone:1.76.1@sha256:62dae32d3bf7a5d665b6bdb184ae8a154f94a4ef3481de0172d9f25768166134

# log là file ghi chi tiết; start_log đặt lại. log_echo=true thì chi tiết cũng hiện ra màn hình.
log=/dev/null
log_echo=false

say() { printf '%s\n' "$*" 2>/dev/null || true; }
die() {
  local code=$1
  shift
  # Thứ tự này gửi thông báo đến stderr, còn lỗi của chính printf thì bỏ qua.
  printf 'Lỗi: %s\n' "$*" >&2 2>/dev/null || true
  write_log "Lỗi: $*"
  exit "$code"
}

# Đầy ổ đĩa thì mất log, nhưng script vẫn chạy tiếp.
write_log() { { printf '%s\n' "$*" >>"$log"; } 2>/dev/null || true; }

step() {
  say "$1"
  write_log "== $(date -u +%Y-%m-%dT%H:%M:%SZ) $1"
}

# logged <lệnh...>: chuyển đầu ra vào log và giữ nguyên mã thoát của lệnh. Lệnh ghi vào pipe chứ không ghi thẳng
# vào file, nên không bao giờ gặp lỗi đầy ổ đĩa.
logged() {
  { "$@" 2>&1 </dev/null; } | {
    while IFS= read -r line || [ -n "$line" ]; do
      write_log "$line"
      if [ "$log_echo" = true ]; then say "$line"; fi
    done
  }
}

# start_log <tên>: ghi vào <tên>.log, giữ một file cũ khi quá 1 MiB. Gọi khi đang giữ khóa.
start_log() {
  log=$state/$1.log
  if [ "$(wc -c 2>/dev/null <"$log" || echo 0)" -gt 1048576 ]; then
    mv -f "$log" "$log.1" 2>/dev/null || true
  fi
}

# setting <tên>: đọc một biến trong file môi trường mà không chạy nội dung của file.
setting() { sed -n "s/^$1=//p" "$state/env" | tail -n 1; }

# Đặt state và kiểm tra cấu hình. Chưa chạy docker, chưa đổi gì.
load_env() {
  local name=${COFFEE_ENV:-} pattern='^[a-z][a-z0-9-]{0,30}$'
  [[ $name =~ $pattern ]] || die 2 "COFFEE_ENV phải là tên môi trường, như staging"
  state=${COFFEE_ROOT:-/opt/coffee-pos}/$name
  project=coffee-pos-$name
  [ -r "$state/env" ] || die 2 "không đọc được $state/env"
  if [ -n "$(find -L "$state/env" -perm -004)" ]; then
    die 2 "mọi người dùng trên máy đọc được file bí mật; hãy chạy: chmod 600 $state/env"
  fi
  [ -n "$(setting POSTGRES_PASSWORD)" ] || die 2 "thiếu POSTGRES_PASSWORD"
  [ -n "$(setting SITE_ADDRESS)" ] || die 2 "thiếu SITE_ADDRESS"
}

# Đặt target và recipient.
load_backup_config() {
  local s3='^s3://[a-z0-9][a-z0-9.-]+(/[A-Za-z0-9._/-]+)?$' name
  recipient=$(setting BACKUP_AGE_RECIPIENT)
  command -v age >/dev/null || die 2 "chưa cài age"
  # Mã hóa thử, vì bản age trên máy có thể không dùng được loại khóa mà age-keygen mới hơn tạo ra.
  [[ $recipient == age1* ]] && age -r "$recipient" <<<thử >/dev/null 2>&1 ||
    die 2 "BACKUP_AGE_RECIPIENT phải là khóa công khai age1... mà age trên máy này dùng được"

  target=$(setting BACKUP_TARGET)
  if [ -z "$target" ]; then
    [ "$COFFEE_ENV" != production ] || die 2 "production phải có BACKUP_TARGET"
    target=$state/backups
    say "Cảnh báo: chưa có BACKUP_TARGET, bản sao lưu nằm trên chính máy này."
  fi
  if [[ $target =~ $s3 ]]; then
    for name in ENDPOINT ACCESS_KEY_ID SECRET_ACCESS_KEY; do
      [ -n "$(setting "BACKUP_S3_$name")" ] || die 2 "thiếu BACKUP_S3_$name"
    done
  elif [[ $target != /* ]]; then
    die 2 "BACKUP_TARGET phải là s3://bucket/thu-muc hoặc đường dẫn tuyệt đối"
  fi
}

# lock_fd <fd> <số giây chờ>. macOS không có flock.
lock_fd() {
  if command -v flock >/dev/null; then flock -w "$2" "$1"; else lockf -s -t "$2" "$1"; fi
}

# Mỗi môi trường chỉ một script chạy tại một thời điểm. Khóa tự nhả khi tiến trình kết thúc.
take_lock() {
  # deploy.sh gọi backup.sh khi đang giữ khóa.
  if [ "${COFFEE_LOCK_HELD:-}" = "$state" ]; then return; fi
  exec 9>>"$state/lock"
  lock_fd 9 "${LOCK_TIMEOUT:-300}" || die 1 "đang có lượt triển khai, sao lưu hoặc khôi phục khác"
  export COFFEE_LOCK_HELD=$state
}

# Đặt work là thư mục tạm chỉ chủ sở hữu đọc được. Gọi khi đang giữ khóa.
make_work_dir() {
  # Dọn phần còn lại của lượt bị ngắt đột ngột, có thể chứa dữ liệu chưa mã hóa.
  rm -rf "${state:?}"/tmp.??????
  # shellcheck disable=SC2034 # Script gọi hàm này dùng.
  work=$(mktemp -d "$state/tmp.XXXXXX")
}

# Image của bản đang chạy; rỗng khi chưa triển khai lần nào.
current_image() { if [ -f "$state/current" ]; then cat "$state/current"; fi; }

# compose <tham số...>: server dùng $image nếu có, không thì dùng bản đang chạy.
compose() {
  local use=${image:-$(current_image)}
  # Lệnh không đụng đến server vẫn cần một tên image để đọc được compose.yaml.
  SERVER_IMAGE=${use:-none} docker compose --project-name "$project" \
    --env-file "$state/env" --file "$deploy_dir/compose.yaml" "$@"
}

# containers <service> [tham số của docker ps...]
containers() {
  local service=$1
  shift
  docker ps -q --filter "label=com.docker.compose.project=$project" \
    --filter "label=com.docker.compose.service=$service" "$@"
}

postgres_running() { [ -n "$(containers postgres --filter status=running)" ]; }

# PostgreSQL không đọc được dữ liệu của phiên bản lớn khác, nên phải biết trước khi thay container.
check_postgres_version() {
  local volume=${project}_postgres-data postgres found
  docker volume inspect "$volume" >/dev/null 2>&1 || return 0
  postgres=$(compose config --images postgres) || die 2 "không đọc được compose.yaml"
  # In phiên bản của image, rồi các phiên bản có trong volume.
  # shellcheck disable=SC2016 # Biến của shell trong container.
  found=$(docker run --rm --network none --entrypoint sh -v "$volume:/data:ro" "$postgres" \
    -c 'echo $PG_MAJOR $(cat /data/*/docker/PG_VERSION 2>/dev/null)' 2>/dev/null) ||
    die 1 "không kiểm tra được phiên bản PostgreSQL; chưa đổi gì"
  case " ${found#* } " in
    " $found " | *" ${found%% *} "*) ;;
    *) die 2 "database là PostgreSQL ${found#* } nhưng compose.yaml dùng PostgreSQL ${found%% *}; xem mục nâng cấp PostgreSQL trong runbook" ;;
  esac
}

# sql <database> <câu lệnh>
sql() { compose exec -T postgres psql -XqtA -v ON_ERROR_STOP=1 -U coffee -d "$1" -c "$2" </dev/null; }

# In số bảng của database coffee; 0 khi database không tồn tại.
count_tables() {
  local exists
  exists=$(sql postgres "SELECT count(*) FROM pg_database WHERE datname = 'coffee'") || return 1
  if [ "$exists" = 0 ]; then echo 0; else sql coffee "SELECT count(*) FROM pg_stat_user_tables"; fi
}

# check_dump <file>: đọc hết bản pg_dump để phát hiện file hỏng, cắt cụt hoặc không có bảng nào.
check_dump() {
  local entries
  [ "$(head -c 5 "$1")" = PGDMP ] || return 1
  compose exec -T postgres pg_restore -f /dev/null <"$1" || return 1
  entries=$(compose exec -T postgres pg_restore --list <"$1") || return 1
  [[ $entries == *"TABLE DATA"* ]]
}

# Chờ /readyz của server trong mạng nội bộ. Image của server không có shell, nên gọi từ Caddy.
wait_ready() {
  local deadline=$((SECONDS + ${READY_TIMEOUT:-60}))
  until compose exec -T caddy wget -q -T 2 -O /dev/null http://server:8080/readyz </dev/null >/dev/null 2>&1; do
    [ "$SECONDS" -lt "$deadline" ] || return 1
    sleep 1
  done
}

# Xóa container server không chạy mà lượt bị kill để lại, kể cả của lệnh migrate. Compose không tự tạo lại
# server khi còn container đang thay dở.
remove_leftovers() {
  local id
  for id in $(containers server -a --filter status=created --filter status=exited --filter status=dead); do
    logged docker rm -f "$id" || true
  done
}

# Chạy server bằng $image hoặc bản hiện tại. Chỉ thành công khi đúng image đó đang phục vụ.
start_server() {
  local id
  remove_leftovers
  logged compose up -d --no-deps server || return 1
  wait_ready || return 1
  id=$(containers server --filter label=com.docker.compose.oneoff=False) || return 1
  [ "$(docker inspect -f '{{.Config.Image}}' "$id" 2>/dev/null)" = "${image:-$(current_image)}" ]
}
