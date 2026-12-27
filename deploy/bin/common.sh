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

# Thời hạn, tính bằng giây. Bảng trong docs/runbooks/deploy.md phải khớp.
pull_timeout=${PULL_TIMEOUT:-600}
migrate_timeout=${MIGRATE_TIMEOUT:-600}
dump_timeout=${DUMP_TIMEOUT:-1800}
# shellcheck disable=SC2034 # Các script khác dùng.
transfer_timeout=3600
up_timeout=180
query_timeout=60
# Thời gian cho một lệnh tự dừng trước khi bị kill -9.
stop_grace=10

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

# limit <số giây> <lệnh hoặc hàm...>: chạy có thời hạn, quá hạn thì dừng cả nhóm tiến trình và trả về 124.
# Lệnh chạy nền còn script đứng chờ bằng wait, nên tín hiệu gửi cho script có tác dụng ngay. Nó không giữ khóa
# (fd 9), nên script chết thì khóa được nhả.
# Mỗi giây watchdog xem script còn sống không: script bị kill -9 thì lệnh cũng bị dừng ngay, không chờ hết hạn.
child=''
watchdog=''
limit() {
  local seconds=$1 status=0 started=$SECONDS i
  shift
  # Mỗi lệnh nền có nhóm tiến trình riêng.
  set -m
  "$@" <&0 9>&- &
  child=$!
  {
    for ((i = 0; i < seconds; i++)); do
      sleep 1
      kill -0 "$$" || break
    done
    kill -TERM -- "-$child"
    for ((i = 0; i < stop_grace; i++)); do
      kill -0 -- "-$child" || exit 0
      sleep 1
    done
    kill -KILL -- "-$child"
  } >/dev/null 2>&1 </dev/null 9>&- &
  watchdog=$!
  disown "$watchdog"
  set +m
  wait "$child" 2>/dev/null || status=$?
  if [ "$status" -gt 128 ] && [ $((SECONDS - started)) -ge "$seconds" ]; then
    # wait chỉ biết tiến trình đứng đầu nhóm đã chết. Lệnh docker có thể còn sống và gửi thêm yêu cầu.
    stop_child
    write_log "Quá thời hạn $seconds giây: $*"
    status=124
  fi
  child=''
  stop_watchdog
  return "$status"
}

stop_watchdog() {
  if [ -n "$watchdog" ]; then kill -KILL -- "-$watchdog" 2>/dev/null || true; fi
  watchdog=''
}

# run <số giây> <lệnh...>: như limit, đầu ra vào log.
run() {
  local seconds=$1
  shift
  limit "$seconds" logged "$@"
}

# Dừng lệnh mà limit đang chạy. Dùng khi script nhận tín hiệu.
stop_child() {
  local i
  stop_watchdog
  [ -n "$child" ] || return 0
  kill -TERM -- "-$child" 2>/dev/null || return 0
  for ((i = 0; i < stop_grace * 5; i++)); do
    kill -0 -- "-$child" 2>/dev/null || return 0
    sleep 0.2
  done
  kill -KILL -- "-$child" 2>/dev/null || true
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
  local name=${COFFEE_ENV:-} pattern='^[a-z][a-z0-9-]{0,30}$' key value
  [[ $name =~ $pattern ]] || die 2 "COFFEE_ENV phải là tên môi trường, như staging"
  state=${COFFEE_ROOT:-/opt/coffee-pos}/$name
  project=coffee-pos-$name
  [ -r "$state/env" ] || die 2 "không đọc được $state/env"
  if [ -n "$(find -L "$state/env" -perm -004)" ]; then
    die 2 "mọi người dùng trên máy đọc được file bí mật; hãy chạy: chmod 600 $state/env"
  fi
  if grep -q $'\r' "$state/env"; then
    die 2 "file env xuống dòng kiểu Windows; hãy chạy: sed -i 's/\\r\$//' $state/env"
  fi
  for key in HTTP_PORT HTTPS_PORT; do
    value=$(setting "$key")
    [[ $value =~ ^[0-9]{0,5}$ ]] || die 2 "$key chỉ là số cổng; địa chỉ đặt ở BIND_ADDRESS"
  done
  value=$(setting BIND_ADDRESS)
  [[ $value =~ ^([0-9]{1,3}(\.[0-9]{1,3}){3})?$ ]] || die 2 "BIND_ADDRESS phải là địa chỉ IPv4"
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
  # Cho người vận hành biết phải dừng tiến trình nào.
  { echo "$$" >"$state/lock"; } 2>/dev/null || true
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
  limit "$query_timeout" docker ps -q --filter "label=com.docker.compose.project=$project" \
    --filter "label=com.docker.compose.service=$service" "$@"
}

postgres_running() { [ -n "$(containers postgres --filter status=running)" ]; }

# Kiểm tra compose.yaml và phiên bản PostgreSQL trước khi thay container nào. PostgreSQL không đọc được dữ liệu
# của phiên bản lớn khác.
check_compose() {
  local volume=${project}_postgres-data postgres found
  postgres=$(limit "$query_timeout" compose config --images postgres 2>>"$log") ||
    die 2 "compose.yaml hoặc file env sai; lý do nằm trong $(basename "$log") trên máy chủ"
  found=$(limit "$query_timeout" docker volume ls -q --filter "name=$volume" 2>>"$log") ||
    die 1 "Docker không trả lời; chưa đổi gì"
  # --filter tìm theo một phần của tên.
  grep -qxF "$volume" <<<"$found" || return 0
  # Tải riêng, vì tín hiệu không ngắt được lệnh nằm trong $(...).
  run "$pull_timeout" compose pull --policy missing postgres || die 1 "không tải được image PostgreSQL; chưa đổi gì"
  # In phiên bản của image, rồi các phiên bản có trong volume.
  # shellcheck disable=SC2016 # Biến của shell trong container.
  found=$(limit "$query_timeout" docker run --rm --network none --entrypoint sh -v "$volume:/data:ro" "$postgres" \
    -c 'echo $PG_MAJOR $(cat /data/*/docker/PG_VERSION 2>/dev/null)' 2>>"$log") ||
    die 1 "không kiểm tra được phiên bản PostgreSQL; chưa đổi gì"
  case " ${found#* } " in
    " $found " | *" ${found%% *} "*) ;;
    *) die 2 "database là PostgreSQL ${found#* } nhưng compose.yaml dùng PostgreSQL ${found%% *}; xem mục nâng cấp PostgreSQL trong runbook" ;;
  esac
}

# sql <database> <câu lệnh>. Không in NOTICE, vì chúng che mất lý do lỗi.
sql() {
  limit $((query_timeout + 30)) compose exec -T \
    -e "PGOPTIONS=-c client_min_messages=warning -c statement_timeout=${query_timeout}s" \
    postgres psql -XqtA -v ON_ERROR_STOP=1 -U coffee -d "$1" -c "$2" </dev/null
}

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
  limit "$dump_timeout" compose exec -T postgres pg_restore -f /dev/null <"$1" || return 1
  entries=$(limit "$query_timeout" compose exec -T postgres pg_restore --list <"$1") || return 1
  [[ $entries == *"TABLE DATA"* ]]
}

# Chờ /readyz của server trong mạng nội bộ. Image của server không có shell, nên gọi từ Caddy.
wait_ready() {
  local deadline=$((SECONDS + ${READY_TIMEOUT:-60}))
  until limit 10 compose exec -T caddy wget -q -T 2 -O /dev/null http://server:8080/readyz </dev/null >/dev/null 2>&1; do
    [ "$SECONDS" -lt "$deadline" ] || return 1
    sleep 1
  done
}

# Xóa container server không chạy mà lượt bị kill để lại, kể cả của lệnh migrate. Compose không tự tạo lại
# server khi còn container đang thay dở.
remove_leftovers() {
  local id
  for id in $(containers server -a --filter status=created --filter status=exited --filter status=dead); do
    run "$query_timeout" docker rm -f "$id" || true
  done
}

# migrate <database>: đưa database lên schema mà image của server cần.
# Một lệnh ALTER đứng chờ khóa sẽ chặn mọi truy vấn đến sau nó, nên chỉ được chờ 5 giây. Khi container bị dừng,
# PostgreSQL phát hiện trong 10 giây và hủy câu lệnh đang chạy.
migrate() {
  local status=0 url="postgres://coffee@postgres:5432/$1?sslmode=disable"
  # Lượt trước bị kill -9 thì lệnh docker của nó còn sống thêm vài giây. Nó giữ khóa này (fd 8), nên phải chờ nó
  # chết rồi mới dọn, nếu không nó có thể bật migration cũ sau khi đã dọn. Khóa nằm trên env vì file đó luôn có.
  exec 8<"$state/env"
  if ! limit 40 lock_fd 8 30; then
    write_log "Lệnh migrate của lượt trước chưa dừng"
    return 1
  fi
  stop_migrations
  remove_leftovers
  migrating=true
  run "$migrate_timeout" compose run --rm --no-deps -T \
    -e "DATABASE_URL=$url&lock_timeout=5000&client_connection_check_interval=10000" server migrate || status=$?
  # Chỉ khi bị cắt ngang thì Docker mới có thể còn đang tạo container.
  if [ "$status" != 124 ]; then migrating=false; fi
  if [ "$status" != 0 ]; then stop_migrations; fi
  exec 8<&-
  return "$status"
}

# Dừng lệnh docker không dừng container migrate, nên phải xóa riêng. Chỉ gọi khi lệnh docker đã chết: từ lúc đó
# không ai bật thêm container, và container đang được bật thì đã có trong danh sách.
# Yêu cầu tạo container mà Docker đã nhận thì vẫn được làm nốt, nên container có thể xuất hiện muộn. Nó không bao
# giờ chạy, nhưng giữ image lại, nên chờ nó một lúc để xóa. Quá lúc đó thì lần triển khai sau xóa.
# docker rm báo lỗi khi "compose run --rm" cũng đang xóa container đó, nên chỉ dựa vào danh sách để biết đã xong.
migrating=false
stop_migrations() {
  local id ids found=false deadline=$((SECONDS + 10))
  while :; do
    if ! ids=$(containers server -a --filter label=com.docker.compose.oneoff=True); then
      step "Cảnh báo: Docker không trả lời, không biết container migrate đã dừng chưa"
      break
    fi
    if [ -z "$ids" ]; then
      if [ "$migrating" = false ] || [ "$found" = true ] || [ "$SECONDS" -ge "$deadline" ]; then break; fi
    elif [ "$found" = true ] && [ "$SECONDS" -ge "$deadline" ]; then
      step "Cảnh báo: chưa xóa được container migrate $(xargs <<<"$ids")"
      break
    else
      found=true
      for id in $ids; do run "$query_timeout" docker rm -f "$id" || true; done
    fi
    sleep 0.2
  done
  migrating=false
}

# Chạy server bằng $image hoặc bản hiện tại. Chỉ thành công khi đúng image đó đang phục vụ.
start_server() {
  local id
  remove_leftovers
  run "$up_timeout" compose up -d --no-deps server || return 1
  wait_ready || return 1
  id=$(containers server --filter label=com.docker.compose.oneoff=False) || return 1
  [ "$(limit "$query_timeout" docker inspect -f '{{.Config.Image}}' "$id" 2>/dev/null)" = "${image:-$(current_image)}" ]
}
