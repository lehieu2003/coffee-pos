#!/usr/bin/env bash
# Test deploy.sh, backup.sh và restore.sh trên Docker cục bộ. Cần Docker và Go.
#
#   TEST_SERVER=real   coffee-server thật (mặc định). Bản lỗi có chủ đích luôn là server giả.
#   TEST_SERVER=fake   server giả cho cả bản tốt; migrate vẫn là lệnh thật
#   deploy_test.sh deploy s3   chỉ chạy các phần đó, trong danh sách parts bên dưới
#
# Các phần chạy song song, mỗi phần một project Compose và cổng ngẫu nhiên trên 127.0.0.1.
# Mọi container, volume, image và file tạm do test tạo được dọn khi kết thúc hoặc bị ngắt.
set -euo pipefail

TEST_SERVER=${TEST_SERVER:-real}
case $TEST_SERVER in fake | real) ;; *) echo "TEST_SERVER phải là fake hoặc real" >&2; exit 2 ;; esac

root=$(cd "$(dirname "$0")/../.." && pwd)
bin=$root/deploy/bin
run=t$$
registry_image=registry:3.1.5@sha256:b16f50434f3fc0f545c4b340b166b0d80f229c027859729bff1407396d006586
rclone_image=$(sed -n 's/^rclone_image=//p' "$bin/common.sh")
postgres_image=$(sed -n 's/^    image: \(postgres:.*\)/\1/p' "$root/deploy/compose.yaml")
parts=${*:-args deploy disk recover stuck late backup restore s3}

tmp=$(mktemp -d)
tmp=$(cd "$tmp" && pwd -P)
export COFFEE_ROOT=$tmp/opt LOCK_TIMEOUT=60
unset COFFEE_ENV COFFEE_LOCK_HELD SERVER_IMAGE SERVER_IMAGE_REPO
jobs_started=''

# sweep <project>: xóa mọi thứ của một project; lỗi khi còn sót.
sweep() {
  local label=label=com.docker.compose.project=$1 ids left=0
  ids=$(docker ps -aq --filter "$label")
  # shellcheck disable=SC2086 # Danh sách ID.
  [ -z "$ids" ] || { left=1; docker rm -fv $ids >/dev/null 2>&1 || true; }
  ids=$(docker volume ls -q --filter "$label")
  # shellcheck disable=SC2086
  [ -z "$ids" ] || { left=1; docker volume rm -f $ids >/dev/null 2>&1 || true; }
  ids=$(docker network ls -q --filter "$label")
  # shellcheck disable=SC2086
  [ -z "$ids" ] || { left=1; docker network rm $ids >/dev/null 2>&1 || true; }
  return "$left"
}

# tree <pid>: tiến trình đó và mọi tiến trình con, kể cả khi chúng có nhóm riêng.
tree() {
  ps -axo pid=,ppid= | awk -v root="$1" '
    { parent[$1] = $2 }
    END {
      found = " " root " "
      do {
        more = 0
        for (i in parent) if (index(found, " " parent[i] " ") && !index(found, " " i " ")) { found = found i " "; more = 1 }
      } while (more)
      print found
    }'
}

cleanup() {
  local status=$? part pid ref i
  trap '' INT TERM HUP
  # deploy.sh có lúc bỏ qua TERM, nên phải kill -9 mọi tiến trình con trước khi dọn.
  for pid in $jobs_started; do
    # shellcheck disable=SC2046 # Danh sách PID.
    kill -9 $(tree "$pid") 2>/dev/null || true
  done
  wait 2>/dev/null || true
  docker rm -fv "coffee-pos-$run-registry" "coffee-pos-$run-s3-store" "coffee-pos-$run-host" "coffee-pos-$run-hung" >/dev/null 2>&1 || true
  for part in $parts; do
    # Docker có thể đang làm nốt yêu cầu cuối của tiến trình vừa bị kill.
    for ((i = 0; i < 10; i++)); do
      if sweep "coffee-pos-$run-$part"; then break; fi
      sleep 0.5
    done
  done
  if [ -n "${repo:-}" ]; then
    # Xóa theo tên, không theo ID: lượt test khác có thể có image cùng nội dung.
    docker image ls --digests --filter "reference=$repo" --format '{{.Repository}}:{{.Tag}} {{.Repository}}@{{.Digest}}' |
      tr ' ' '\n' | grep -v '<none>' | sort -u | while read -r ref; do
      docker image rm "$ref" >/dev/null 2>&1 || true
    done
  fi
  rm -rf "${tmp:?}"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM HUP

# --- Công cụ kiểm tra. Mỗi phần chạy trong subshell riêng, có biến failed và thư mục work riêng.

ok() { echo "ok    $1"; }
bad() {
  echo "FAIL  $1"
  failed=1
}

# expect <mã thoát> <tên> <lệnh...>. Mã "lỗi" nghĩa là khác 0.
expect() {
  local want=$1 name=$2 got=0
  shift 2
  "$@" >"$work/out" 2>&1 || got=$?
  if [ "$got" = "$want" ] || { [ "$want" = lỗi ] && [ "$got" != 0 ]; }; then
    ok "$name"
  else
    bad "$name: thoát $got, cần $want"
    sed 's/^/        /' "$work/out"
    if [ -f "$state/deploy.log" ]; then tail -n 30 "$state/deploy.log" | sed 's/^/        log: /'; fi
  fi
}

# same <tên> <có> <cần>
same() {
  if [ "$2" = "$3" ]; then ok "$1"; else bad "$1: có [$2], cần [$3]"; fi
}

# says <tên> <chữ>: đầu ra của lệnh expect gần nhất có chữ này.
says() {
  if grep -qF -- "$2" "$work/out"; then ok "$1"; else bad "$1: không thấy [$2]"; sed 's/^/        /' "$work/out"; fi
}

# lacks <tên> <chữ>: đầu ra của lệnh expect gần nhất không có chữ này.
lacks() {
  if grep -qF -- "$2" "$work/out"; then bad "$1: có [$2]"; sed 's/^/        /' "$work/out"; else ok "$1"; fi
}

# start <lệnh...>: chạy nền, đặt pid.
start() {
  "$@" >"$work/out" 2>&1 &
  pid=$!
}

# finish <số giây> <mã thoát> <tên>: chờ lệnh của start. Quá hạn thì dừng nó và báo lỗi.
finish() {
  local got=0
  ended() { ! kill -0 "$pid" 2>/dev/null; }
  if until_true "$1" ended; then
    wait "$pid" 2>/dev/null || got=$?
    expect "$2" "$3" sh -c 'cat "$1"; exit "$2"' sh <(cat "$work/out") "$got"
  else
    bad "$3: còn chạy sau $1 giây"
    # shellcheck disable=SC2046 # Danh sách PID.
    kill -9 $(tree "$pid") 2>/dev/null
    wait "$pid" 2>/dev/null
  fi
}

# stub_docker <mẫu> <lệnh>: đặt stub là PATH có lệnh docker giả. Tham số khớp mẫu thì chạy lệnh đó trước, còn
# lại chuyển cho docker thật.
stub_docker() {
  mkdir -p "$work/stub"
  {
    echo '#!/usr/bin/env bash'
    printf 'real=%q\n' "$(command -v docker)"
    printf 'if [[ "$*" == *%q* ]]; then\n%s\nfi\n' "$1" "$2"
    echo 'exec "$real" "$@"'
  } >"$work/stub/docker"
  chmod +x "$work/stub/docker"
  stub=$work/stub:$PATH
}

# env_file <đích sao lưu> [địa chỉ]
env_file() {
  cat <<ENV
SERVER_IMAGE_REPO=$repo
SITE_ADDRESS=${2:-:80}
BIND_ADDRESS=127.0.0.1
HTTP_PORT=0
HTTPS_PORT=0
POSTGRES_PASSWORD=test-only
BACKUP_AGE_RECIPIENT=$recipient
BACKUP_TARGET=$1
ENV
}

write_env() {
  mkdir -p "$state"
  env_file "$@" >"$state/env"
  chmod 600 "$state/env"
}

# container <service> [tham số của docker ps...]
container() {
  local service=$1
  shift
  docker ps -q --filter "label=com.docker.compose.project=coffee-pos-$COFFEE_ENV" \
    --filter "label=com.docker.compose.service=$service" "$@"
}

running_image() { docker inspect -f '{{.Config.Image}}' "$(container server)" 2>/dev/null; }

sql() { docker exec -i "$(container postgres)" psql -XqtA -v ON_ERROR_STOP=1 -U coffee -d "${2:-coffee}" -c "$1"; }

counts() { sql "SELECT (SELECT count(*) FROM users) || ' ' || (SELECT count(*) FROM products)"; }

seed() {
  sql "
    INSERT INTO users (username, display_name, password_hash)
      SELECT 'nv' || n, 'Nhân viên ' || n, 'x' FROM generate_series(1, 3) n;
    INSERT INTO categories (name, name_key) VALUES ('Cà phê', 'ca phe');
    INSERT INTO products (category_id, name, name_key)
      SELECT c.id, 'Món ' || n, 'mon ' || n FROM categories c, generate_series(1, 5) n;"
}

port() { docker port "$(container caddy)" "$1/tcp" | sed -n '1s/.*://p'; }
get() {
  local path=$1
  shift
  curl -fsS -m 5 "$@" "http://127.0.0.1:$(port 80)$path"
}
version() { get /v1/meta | sed -n 's/.*"version":"\([^"]*\)".*/\1/p'; }
backups() { find "$1" -name "coffee-pos-$COFFEE_ENV-*.dump.age" | wc -l | tr -d ' '; }

# old_backups <thư mục> <số lượng>: các bản từ năm 2020.
old_backups() {
  local i name
  mkdir -p "$1"
  for ((i = 1; i <= $2; i++)); do
    name=$1/coffee-pos-$COFFEE_ENV-$(printf '202001%02d' "$i")T000000Z.dump.age
    echo cũ >"$name"
    touch -t "$(printf '202001%02d0000' "$i")" "$name"
  done
}

# until_true <số giây> <lệnh...>
until_true() {
  local deadline=$((SECONDS + $1))
  shift
  until "$@" 2>/dev/null; do
    [ "$SECONDS" -lt "$deadline" ] || return 1
    sleep 0.05
  done
}

# --- Các phần

# Tham số là dữ liệu không tin cậy: không có lệnh docker nào được chạy, không có file nào đổi.
part_args() {
  local hex=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef name value before
  write_env "$work/target"
  mkdir "$work/stub"
  printf '#!/bin/sh\ntouch "%s"\nexit 1\n' "$work/docker-called" >"$work/stub/docker"
  chmod +x "$work/stub/docker"
  export PATH=$work/stub:$PATH
  cd "$work" || return
  before=$(find "$state" | sort)

  while IFS='|' read -r name value; do
    value=${value//REPO/$repo}
    value=${value//HEX/$hex}
    expect 2 "từ chối $name" "$bin/deploy.sh" "$value"
  done <<'CASES'
tham số rỗng|
tag|REPO:latest
không có digest|REPO
digest ngắn|REPO@sha256:0123
digest dài|REPO@sha256:HEXa
digest viết hoa|REPO@sha256:ABCDEF6789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
thuật toán khác|REPO@sha512:HEX
tag kèm digest|REPO:latest@sha256:HEX
image khác|example.com/other@sha256:HEX
tiền tố của image|xREPO@sha256:HEX
hai digest|REPO@sha256:HEX@sha256:HEX
chèn lệnh|REPO@sha256:HEX;touch pwned
thay thế lệnh|$(touch pwned)
backtick|`touch pwned`
tham số thừa trong chuỗi|REPO@sha256:HEX --force
khoảng trắng đầu|  REPO@sha256:HEX
cờ lạ|--help
CASES
  expect 2 "từ chối xuống dòng ở cuối" "$bin/deploy.sh" "$repo@sha256:$hex"$'\n'
  expect 2 "từ chối dòng thứ hai" "$bin/deploy.sh" "$repo@sha256:$hex"$'\ntouch pwned'
  expect 2 "từ chối khi không có tham số" "$bin/deploy.sh"
  expect 2 "từ chối hai tham số" "$bin/deploy.sh" "$repo@sha256:$hex" "$repo@sha256:$hex"
  expect 2 "từ chối COFFEE_ENV có đường dẫn" env COFFEE_ENV=../x "$bin/deploy.sh" "$repo@sha256:$hex"
  expect 2 "từ chối môi trường chưa cấu hình" env COFFEE_ENV=missing "$bin/deploy.sh" "$repo@sha256:$hex"
  # Như command= trong authorized_keys, sshd chạy lệnh qua shell của người dùng.
  # shellcheck disable=SC2016 # Chuỗi tấn công, không được mở rộng.
  expect 2 "khóa SSH giới hạn lệnh không chạy được lệnh khác" \
    env SSH_ORIGINAL_COMMAND='$(touch pwned); touch pwned' sh -c "'$bin/deploy.sh' \"\$SSH_ORIGINAL_COMMAND\""
  same "không chạy lệnh chèn vào" "$([ -e "$work/pwned" ] && echo có || echo không)" không
  same "không đổi file" "$(find "$state" | sort)" "$before"

  # Cấu hình sai cũng phải dừng trước khi chạy docker.
  mkdir -p "$COFFEE_ROOT/production"
  sed '/^BACKUP_TARGET=/d' "$state/env" >"$COFFEE_ROOT/production/env"
  chmod 600 "$COFFEE_ROOT/production/env"
  expect 2 "production thiếu đích thì không sao lưu" env COFFEE_ENV=production "$bin/backup.sh"
  says "lỗi nêu tên biến" BACKUP_TARGET
  expect 2 "production thiếu đích thì không triển khai" \
    env COFFEE_ENV=production "$bin/deploy.sh" "$repo@sha256:$hex"

  # age trong apt không mã hóa được cho khóa hậu lượng tử mà age-keygen mới tạo.
  for value in age1pq1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq age1sai ''; do
    sed -i.bak "s/^BACKUP_AGE_RECIPIENT=.*/BACKUP_AGE_RECIPIENT=$value/" "$state/env"
    expect 2 "deploy.sh từ chối khóa [$value]" "$bin/deploy.sh" "$repo@sha256:$hex"
    expect 2 "backup.sh từ chối khóa [$value]" "$bin/backup.sh"
    says "lỗi nêu tên biến" BACKUP_AGE_RECIPIENT
  done

  write_env "$work/target"
  sed -i.bak 's/^HTTP_PORT=.*/HTTP_PORT=127.0.0.1:8080/' "$state/env"
  expect 2 "HTTP_PORT kèm địa chỉ" "$bin/deploy.sh" "$repo@sha256:$hex"
  says "chỉ đúng biến" HTTP_PORT
  says "chỉ biến thay thế" BIND_ADDRESS
  write_env "$work/target"
  sed -i.bak 's/^BIND_ADDRESS=.*/BIND_ADDRESS=::/' "$state/env"
  expect 2 "BIND_ADDRESS không phải IPv4" "$bin/deploy.sh" "$repo@sha256:$hex"
  says "chỉ đúng biến" BIND_ADDRESS
  write_env "$work/target"
  sed -i.bak $'s/$/\r/' "$state/env"
  expect 2 "file env kiểu Windows" "$bin/deploy.sh" "$repo@sha256:$hex"
  says "nói rõ nguyên nhân" "kiểu Windows"

  write_env "$work/target"
  chmod 644 "$state/env"
  expect 2 "từ chối file env ai cũng đọc được" "$bin/deploy.sh" "$repo@sha256:$hex"
  says "chỉ lệnh cần chạy" "chmod 600 $state/env"
  expect 2 "backup.sh cũng từ chối" "$bin/backup.sh"
  same "không chạy docker" "$([ -e "$work/docker-called" ] && echo có || echo không)" không
}

part_deploy() {
  local id holder missing caddy_ip big
  write_env "$work/target"

  expect 1 "lần đầu không tải được image" "$bin/deploy.sh" "$repo@sha256:$(printf '%064d' 0)"
  lacks "không nói có bản đang chạy" "bản đang chạy không đổi"
  expect 1 "lần đầu lỗi, chưa có bản trước" env READY_TIMEOUT=2 "$bin/deploy.sh" "$broken"
  same "không để lại bản lỗi" "$(container server -a)$(cat "$state/current" 2>/dev/null)" ""

  expect 0 "triển khai lần đầu" "$bin/deploy.sh" "$v1"
  same "bản 1 phục vụ" "$(version)" 1.0.0
  same "current là bản 1" "$(cat "$state/current")" "$v1"
  same "chỉ Caddy mở cổng" "$(docker ps --filter "label=com.docker.compose.project=coffee-pos-$COFFEE_ENV" \
    --format '{{.Label "com.docker.compose.service"}} {{.Ports}}' | sed -n 's/^\([a-z]*\) .*->.*/\1/p')" caddy
  same "mặc định chỉ nghe IPv4" "$(SERVER_IMAGE=x SITE_ADDRESS=x POSTGRES_PASSWORD=x \
    docker compose -f "$root/deploy/compose.yaml" config --format json |
    tr -d ' \n' | grep -o '"host_ip":"[^"]*"' | xargs)" "host_ip:0.0.0.0 host_ip:0.0.0.0"
  same "server không chạy bằng root" "$(docker inspect -f '{{.Config.User}}' "$(container server)")" 65532
  same "mọi container có giới hạn CPU và RAM" "$(docker inspect -f '{{if and .HostConfig.Memory .HostConfig.NanoCpus}}ok{{end}}' \
    "$(container server)" "$(container postgres)" "$(container caddy)" | xargs)" "ok ok ok"
  # Các dải mạng riêng nằm trong TRUSTED_PROXIES của compose.yaml.
  caddy_ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$(container caddy)")
  same "server tin địa chỉ của Caddy" \
    "$(grep -Eq '^(10|172\.(1[6-9]|2[0-9]|3[01])|192\.168)\.' <<<"$caddy_ip" && echo có || echo "$caddy_ip")" có
  if [ "$TEST_SERVER" = fake ]; then
    get /forwarded-for -H 'X-Forwarded-For: 203.0.113.9' >"$work/ip"
  else
    curl -s -m 10 -o /dev/null -H 'Content-Type: application/json' -H 'X-Forwarded-For: 203.0.113.9' \
      -d '{"username":"khong-co","password":"sai-mat-khau"}' "http://127.0.0.1:$(port 80)/v1/auth/login"
    sql "SELECT host(ip) FROM login_attempts" >"$work/ip"
  fi
  same "server nhận được một địa chỉ" "$(grep -c '[0-9a-f]' "$work/ip")" 1
  same "Caddy bỏ X-Forwarded-For do client gửi" "$(grep -c 203.0.113.9 "$work/ip")" 0
  same "địa chỉ là của client, không phải của Caddy" "$(grep -cF "$caddy_ip" "$work/ip")" 0
  same "không có HSTS trên HTTP" "$(get /healthz -D - | grep -ci strict-transport)" 0
  seed

  big=$((3 * 1024 * 1024))
  head -c "$big" /dev/zero >"$state/deploy.log"
  expect 0 "triển khai bản 2" "$bin/deploy.sh" "$v2"
  same "log lớn được xoay vòng" "$([ "$(wc -c <"$state/deploy.log")" -lt "$big" ] && wc -c <"$state/deploy.log.1" | tr -d ' ')" "$big"
  same "bản 2 phục vụ" "$(version)" 2.0.0
  same "current là bản 2" "$(cat "$state/current")" "$v2"
  same "previous là bản 1" "$(cat "$state/previous")" "$v1"
  same "dữ liệu còn nguyên" "$(counts)" "3 5"
  same "đã sao lưu trước khi migrate" "$([ "$(backups "$work/target")" -ge 1 ] && echo có)" có

  expect 1 "/readyz lỗi thì quay lại" env READY_TIMEOUT=4 "$bin/deploy.sh" "$broken"
  same "bản 2 vẫn phục vụ" "$(version)" 2.0.0
  same "/readyz trả 200" "$(get /readyz >/dev/null && echo ok)" ok
  same "current vẫn là bản 2" "$(cat "$state/current")" "$v2"

  id=$(container server)
  expect 1 "migrate lỗi" "$bin/deploy.sh" "$bad_migrate"
  missing=$repo@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
  expect 1 "image không tồn tại" "$bin/deploy.sh" "$missing"

  (
    # shellcheck source=deploy/bin/common.sh
    . "$bin/common.sh"
    exec 9>>"$state/lock"
    lock_fd 9 0
    touch "$work/held"
    # exec để kill nhả khóa ngay.
    exec sleep 60
  ) &
  holder=$!
  until_true 10 test -e "$work/held"
  expect 1 "đang có lượt khác" env LOCK_TIMEOUT=1 "$bin/deploy.sh" "$v1"
  kill "$holder" 2>/dev/null || true
  wait "$holder" 2>/dev/null || true

  write_env /dev/null/target
  expect 1 "sao lưu lỗi thì không triển khai" "$bin/deploy.sh" "$v1"
  write_env "$work/target"
  same "server không bị khởi động lại" "$(container server)" "$id"
  same "current không đổi" "$(cat "$state/current")" "$v2"

  echo "$broken" >"$state/current"
  expect 3 "bản trước cũng lỗi" env READY_TIMEOUT=2 "$bin/deploy.sh" "$broken"
}

# Đầy ổ đĩa ở thư mục trạng thái. Script chạy trong container có tmpfs nhỏ, nên không cần root trên máy.
part_disk() {
  local host=coffee-pos-$run-host fill
  docker run -d --name "$host" --tmpfs /state:size=8m -v /var/run/docker.sock:/var/run/docker.sock \
    -v "$root/deploy:$root/deploy:ro" -e "COFFEE_ENV=$COFFEE_ENV" -e COFFEE_ROOT=/state \
    "$repo:host" sleep 600 >/dev/null
  on_host() { docker exec -i "$host" "$@"; }
  host_deploy() { docker exec -e "READY_TIMEOUT=${2:-60}" "$host" "$bin/deploy.sh" "$1"; }
  on_host mkdir "/state/$COFFEE_ENV"
  env_file /state/target | on_host sh -c "umask 077; cat >/state/$COFFEE_ENV/env"

  # during_switch <lệnh>: chạy lệnh trong thư mục trạng thái ngay khi bắt đầu đổi image.
  during_switch() {
    on_host timeout 90 sh -c "cd /state/$COFFEE_ENV; : >deploy.log
      until grep -q 'Đổi sang bản mới' deploy.log; do sleep 0.02; done; $1" >/dev/null 2>&1 &
  }
  # Lấp đầy ổ đĩa. deploy.log vẫn có thể còn chỗ trống trong block cuối, nên có thêm cách lấp cả phần đó.
  fill='cat /dev/zero >full 2>/tmp/fill'
  current() { on_host cat "/state/$COFFEE_ENV/current"; }
  free_disk() {
    wait "$!" 2>/dev/null || true
    # Không thử ghi lúc này: đổi tên file trạng thái có thể vừa giải phóng một block.
    same "ổ đĩa đã đầy khi đổi image" "$(on_host grep -c "No space left" /tmp/fill)" 1
    on_host sh -c "cd /state/$COFFEE_ENV; rm -f full /tmp/fill; : >deploy.log"
  }

  expect 0 "chuẩn bị" host_deploy "$v1"

  during_switch "$fill"
  expect 1 "đầy đĩa, bản mới lỗi" host_deploy "$broken" 4
  same "bản trước đang chạy" "$(running_image) $(version)" "$v1 1.0.0"
  same "current đúng với bản đang chạy" "$(current)" "$v1"
  free_disk

  during_switch "$fill; cat /dev/zero >>deploy.log"
  expect 1 "đầy cả phần trống cuối deploy.log, bản mới lỗi" host_deploy "$broken" 4
  same "bản trước đang chạy" "$(running_image) $(version)" "$v1 1.0.0"
  same "current đúng với bản đang chạy" "$(current)" "$v1"
  free_disk

  during_switch "$fill; cat /dev/zero >>deploy.log"
  expect 0 "đầy đĩa, bản mới tốt" host_deploy "$v2"
  same "bản mới đang chạy" "$(running_image) $(version)" "$v2 2.0.0"
  same "current đúng với bản đang chạy" "$(current)" "$v2"
  free_disk

  during_switch "rm -f current.new"
  expect 1 "bản mới tốt nhưng không lưu được trạng thái" host_deploy "$v1"
  same "quay lại bản trước" "$(running_image) $(version)" "$v2 2.0.0"
  same "current đúng với bản đang chạy" "$(current)" "$v2"

  on_host sh -c "cd /state/$COFFEE_ENV; $fill; cat /dev/zero >>deploy.log" >/dev/null 2>&1
  expect 1 "đĩa đầy từ trước thì không đổi image" host_deploy "$v1"
  same "bản cũ đang chạy" "$(running_image) $(version)" "$v2 2.0.0"
}

# leftover <tên> <nhãn thêm> <image>: container ở trạng thái created như khi script bị kill -9 giữa chừng.
leftover() {
  docker inspect -f '{{range $k, $v := .Config.Labels}}{{$k}}={{$v}}{{println}}{{end}}' "$(container server)" |
    grep '^com.docker.compose' | grep -v "^${2%%=*}=" >"$work/labels"
  echo "$2" >>"$work/labels"
  docker create --name "$1" --label-file "$work/labels" "$3" >/dev/null
}

# Trạng thái lạ khi bắt đầu: container sót, database trống, sai phiên bản PostgreSQL.
part_recover() {
  local project=coffee-pos-$COFFEE_ENV copy=$work/deploy before id
  write_env "$work/target"
  expect 0 "chuẩn bị" "$bin/deploy.sh" "$v1"
  seed

  leftover "0123456789ab_$project-server-1" "com.docker.compose.replace=$project-server-1" "$v1"
  leftover "$project-server-run-0123456789ab" com.docker.compose.oneoff=True "$v1"
  docker rm -f "$(container server)" >/dev/null
  mkdir "$state/tmp.abcdef"
  echo "chưa mã hóa" >"$state/tmp.abcdef/plain.dump"
  sql "CREATE DATABASE coffee_restore" postgres
  expect 0 "triển khai lại khi có container sót" env READY_TIMEOUT=15 "$bin/deploy.sh" "$v1"
  same "xóa bản dump mà restore.sh bị kill để lại" "$(find "$state" -name plain.dump)" ""
  same "xóa database tạm mà restore.sh bị kill để lại" \
    "$(sql "SELECT count(*) FROM pg_database WHERE datname = 'coffee_restore'" postgres)" 0
  same "chỉ còn một container server" "$(container server -a | wc -l | tr -d ' ')" 1
  same "server phục vụ" "$(version)" 1.0.0

  cp -R "$root/deploy" "$copy"
  id=$(container postgres)
  sed -i.bak "s|mem_limit: 1g|mem_limit: sai|" "$copy/compose.yaml"
  expect 2 "compose.yaml sai" "$copy/bin/deploy.sh" "$v2"
  same "lý do của compose nằm trong log" "$([ "$(grep -c mem_limit "$state/deploy.log")" -ge 1 ] && echo có)" có
  sed -i.bak "s|mem_limit: sai|mem_limit: 1g|" "$copy/compose.yaml"
  sed -i.bak "s|^    image: postgres:.*|    image: $repo:pg99|" "$copy/compose.yaml"
  expect 2 "từ chối khi phiên bản PostgreSQL khác volume" "$copy/bin/deploy.sh" "$v2"
  says "nói rõ hai phiên bản" 99
  expect 2 "restore.sh cũng từ chối" "$copy/bin/restore.sh" --confirm-overwrite "$state/env"
  same "PostgreSQL không bị đụng đến" "$(container postgres)" "$id"
  same "server vẫn phục vụ" "$(version)" 1.0.0

  # Cấu hình PostgreSQL mới làm nó không chạy được: phải có bản sao lưu từ trước đó.
  before=$(backups "$work/target")
  sed -i.bak "s|^    image: .*:pg99|    image: $repo:pgbad|" "$copy/compose.yaml"
  # /readyz của server giả không đọc database, nên nó vẫn được coi là đang phục vụ.
  expect "$([ "$TEST_SERVER" = real ] && echo 3 || echo 1)" "PostgreSQL không lên thì mã thoát đúng với /readyz" "$copy/bin/deploy.sh" "$v2"
  same "đã sao lưu trước khi thay PostgreSQL" "$(backups "$work/target")" "$((before + 1))"

  docker rm -f "$(container server -a)" "$(container postgres -a)" >/dev/null
  docker volume rm "${project}_postgres-data" >/dev/null
  expect 2 "có current mà database trống" "$bin/deploy.sh" "$v1"
  says "hướng dẫn khôi phục" restore.sh
  same "không tạo bảng" "$(sql "SELECT count(*) FROM pg_stat_user_tables")" 0
  expect 0 "khôi phục rồi triển khai được" \
    "$bin/restore.sh" --identity "$tmp/key" "$(find "$work/target" -name '*.dump.age' | sort | tail -n 1)"
  same "dữ liệu trở lại" "$(counts) $(version)" "3 5 1.0.0"
}

part_backup() {
  local target=$work/target file day i
  write_env "$target"
  expect 0 "chuẩn bị" "$bin/deploy.sh" "$v1"
  expect 0 "sao lưu khi chưa có nhân viên nào" "$bin/backup.sh"
  same "bản trống có tên riêng" "$(find "$target" -name '*Z-empty.dump.age' | wc -l | tr -d ' ')" 1
  rm -f "${target:?}"/*-empty.dump.age
  seed

  old_backups "$target" 10
  for ((i = 1; i <= 8; i++)); do echo trống >"$target/coffee-pos-$COFFEE_ENV-2020020${i}T000000Z-empty.dump.age"; done
  echo sai giờ >"$target/coffee-pos-$COFFEE_ENV-20990101T000000Z.dump.age"
  echo khác >"$target/ghi-chu.txt"
  echo khác >"$target/coffee-pos-$COFFEE_ENV-2-20200101T000000Z.dump.age"
  echo khác >"$target/coffee-pos-$COFFEE_ENV-20200101T000000Z.dump.age.bak"
  touch -t 202001010000 "$target/ghi-chu.txt" "$target/"*-2-2020* "$target/"*.bak
  write_env /dev/null/target
  expect lỗi "đích không ghi được" "$bin/backup.sh"
  write_env "$target"
  same "lỗi thì giữ bản cũ" "$(backups "$target")" 20

  expect 0 "sao lưu" "$bin/backup.sh"
  says "cảnh báo bản có giờ ở tương lai" 20990101T000000Z
  file=$(find "$target" -name "coffee-pos-$COFFEE_ENV-*" -newer "$state/env" -name '*Z.dump.age')
  # 7 bản gần nhất (1 mới, 6 cũ), bản có giờ ở tương lai, và bản của môi trường có tên gần giống.
  same "bản nào cũng quá hạn thì vẫn giữ 7 bản" "$(backups "$target")" 9
  same "bản trống không được tính và bị xóa" "$(find "$target" -name '*-empty.dump.age' | wc -l | tr -d ' ')" 0
  same "không xóa bản có giờ ở tương lai" "$(find "$target" -name '*-20990101T*' | wc -l | tr -d ' ')" 1
  same "giữ các bản mới nhất" "$(find "$target" -name '*-20200105T*' | wc -l | tr -d ' ')" 1
  same "xóa các bản cũ nhất" "$(find "$target" -name '*-20200104T*' | wc -l | tr -d ' ')" 0
  same "giữ file không phải của mình" "$(cat "$target/ghi-chu.txt" "$target/"*-2-2020* "$target/"*.bak | xargs)" "khác khác khác"
  same "bản sao lưu đã mã hóa" "$(head -c 21 "$file")" age-encryption.org/v1
  same "giải mã ra bản pg_dump" "$(age -d -i "$tmp/key" "$file" | head -c 5)" PGDMP
  same "không còn file chưa mã hóa" "$(find "$state" -name '*.dump' | wc -l | tr -d ' ')" 0

  day=$(date -u +%Y%m%d)
  for ((i = 0; i < 8; i++)); do echo mới >"$target/coffee-pos-$COFFEE_ENV-${day}T00000${i}Z.dump.age"; done
  expect 0 "sao lưu khi có hơn 7 bản còn hạn" "$bin/backup.sh"
  same "giữ mọi bản còn hạn, xóa bản quá hạn" "$(backups "$target")" 12

  sql "DELETE FROM products; DELETE FROM users"
  expect 1 "database mất hết dữ liệu thì báo lỗi" "$bin/backup.sh"
  says "nói rõ lý do" "không có nhân viên"
  expect 1 "và không triển khai" "$bin/deploy.sh" "$v2"
  sql "DROP DATABASE coffee WITH (FORCE)" postgres
  sql "CREATE DATABASE coffee" postgres
  expect 1 "database không có bảng" "$bin/backup.sh"
  same "lỗi thì giữ mọi bản cũ" "$(backups "$target")" 12
}

part_restore() {
  local target=$work/target file pid got kept
  write_env "$target"
  expect 0 "chuẩn bị" "$bin/deploy.sh" "$v1"
  seed
  expect 0 "sao lưu" "$bin/backup.sh"
  file=$(find "$target" -name '*Z.dump.age')

  expect 1 "không ghi đè khi thiếu cờ" "$bin/restore.sh" --identity "$tmp/key" "$file"
  same "dữ liệu còn nguyên" "$(counts)" "3 5"

  sql "DELETE FROM products"
  age -d -i "$tmp/key" "$file" >"$work/plain"
  head -c "$(($(wc -c <"$work/plain") - 200))" "$work/plain" >"$work/truncated"
  expect 1 "từ chối bản bị cắt cụt" "$bin/restore.sh" --confirm-overwrite "$work/truncated"
  : >"$work/empty"
  expect 1 "từ chối bản rỗng" "$bin/restore.sh" --confirm-overwrite "$work/empty"
  same "bản hỏng không đụng dữ liệu" "$(counts)" "3 0"

  expect 0 "khôi phục có cờ, đọc từ stdin" "$bin/restore.sh" --confirm-overwrite - <"$work/plain"
  same "số nhân viên và món khớp" "$(counts) $(version)" "3 5 1.0.0"
  kept=$(sql "SELECT datname FROM pg_database WHERE datname LIKE 'coffee_before_%'" postgres)
  same "giữ lại database cũ" "$(sql "SELECT count(*) FROM products" "${kept:-coffee}")" 0

  # Lỗi sau khi server đã dừng: server phải chạy lại với dữ liệu cũ.
  sql "DELETE FROM products"
  stub_docker "coffee_restore RENAME TO coffee" "exit 1"
  expect 1 "đổi tên database lỗi" env "PATH=$stub" "$bin/restore.sh" --confirm-overwrite "$work/plain"
  lacks "không có dòng NOTICE che lý do" NOTICE
  same "server chạy lại với dữ liệu cũ" "$(counts) $(version)" "3 0 1.0.0"
  # Lần đổi tên thứ hai lỗi thì lần thứ nhất cũng phải bị hủy, nếu không sẽ không còn database coffee.
  # shellcheck disable=SC2016 # Biến của script giả.
  stub_docker "coffee_restore RENAME TO coffee" \
    '"$real" exec '"$(container postgres)"' psql -U coffee -d postgres -c "DROP DATABASE coffee_restore WITH (FORCE)"'
  expect 1 "chỉ đổi được một tên" env "PATH=$stub" "$bin/restore.sh" --confirm-overwrite "$work/plain"
  same "đổi cả hai tên hoặc không đổi gì" "$(counts) $(version)" "3 0 1.0.0"

  # SSH rớt ngay sau khi server dừng: mọi lần ghi ra màn hình sau đó đều lỗi.
  sql "DELETE FROM products"
  { "$bin/restore.sh" --confirm-overwrite "$work/plain" 2>&1; echo $? >"$work/code"; } | sed '/Stopped/q' >"$work/out"
  until_true 90 test -s "$work/code"
  says "đã ngắt sau khi server dừng" Stopped
  same "rớt SSH: vẫn khôi phục xong" "$(cat "$work/code") $(counts) $(version)" "0 3 5 1.0.0"

  # Có terminal thì rớt SSH còn gửi HUP.
  sql "DELETE FROM products"
  "$bin/restore.sh" --confirm-overwrite "$work/plain" >"$work/out" 2>&1 &
  pid=$!
  server_down() { [ -z "$(container server)" ]; }
  until_true 60 server_down
  kill -HUP "$pid"
  kill -TERM "$pid"
  got=0
  wait "$pid" || got=$?
  same "HUP và TERM: vẫn khôi phục xong" "$got $(counts) $(version)" "0 3 5 1.0.0"
  same "không còn file chưa mã hóa" "$(find "$state" -name '*.dump' | wc -l | tr -d ' ')" 0

  # Mất hẳn database.
  docker stop "$(container server)" >/dev/null
  sql "DROP DATABASE coffee WITH (FORCE)" postgres
  expect 0 "khôi phục sau khi mất database" "$bin/restore.sh" --identity "$tmp/key" "$file"
  same "số nhân viên và món khớp" "$(counts) $(version)" "3 5 1.0.0"
}

# Không lệnh nào treo vô hạn, và tín hiệu dừng được sạch trước khi đổi bản.
part_stuck() {
  local pid ids holder hung stub
  oneoff() { container server -a --filter label=com.docker.compose.oneoff=True; }
  migrating() { [ -n "$(oneoff)" ]; }
  # backup.sh cần khóa, nên chạy được ngay nghĩa là không tiến trình nào còn giữ khóa.
  lock_is_free() { expect 0 "$1" env LOCK_TIMEOUT=1 "$bin/backup.sh"; }
  none_alive() {
    # shellcheck disable=SC2086 # Danh sách PID.
    ! ps -o pid= -p "$(xargs <<<"$ids" | tr ' ' ,)" >/dev/null
  }
  write_env "$work/target"
  expect 0 "chuẩn bị" "$bin/deploy.sh" "$v1"
  seed

  # Migration đứng chờ một transaction dài thì mọi truy vấn sau nó cũng phải chờ.
  sql "BEGIN; SELECT count(*) FROM products; SELECT pg_sleep(100); COMMIT" >/dev/null 2>&1 &
  holder=$!
  waiting() { [ "$(sql "SELECT count(*) FROM pg_stat_activity WHERE $1")" != 0 ]; }
  until_true 10 waiting "query LIKE 'BEGIN; SELECT%' AND wait_event = 'PgSleep'"
  start "$bin/deploy.sh" "$locking"
  until_true 40 waiting "query LIKE '%test_only%' AND wait_event_type = 'Lock'"
  same "truy vấn khác không bị nghẽn quá lâu" \
    "$(sql "SET statement_timeout = '9s'; SELECT count(*) FROM products" 2>&1 | tail -n 1)" 5
  finish 30 1 "migration không lấy được khóa thì bỏ cuộc"
  same "bản cũ vẫn phục vụ" "$(version)" 1.0.0
  sql "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE query LIKE 'BEGIN; SELECT%'" >/dev/null
  wait "$holder" 2>/dev/null

  start env MIGRATE_TIMEOUT=3 "$bin/deploy.sh" "$hang_migrate"
  finish 40 1 "migration quá thời hạn"
  same "container migrate đã dừng" "$(oneoff)" ""

  start "$bin/deploy.sh" "$hang_migrate"
  until_true 40 migrating
  ids=$(tree "$pid")
  # Các lệnh trong mục "Khi một script bị treo" của runbook.
  same "file lock có PID của script" "$(ps -o args= -p "$(cat "$state/lock")" | grep -c deploy.sh)" 1
  kill "$(cat "$state/lock")"
  finish 20 1 "TERM lúc đang migrate"
  same "container migrate đã dừng" "$(oneoff)" ""
  same "không còn tiến trình con" "$(until_true 5 none_alive && echo hết)" hết
  lock_is_free "khóa đã nhả sau TERM"
  same "bản cũ vẫn phục vụ" "$(version) $(cat "$state/current")" "1.0.0 $v1"

  start "$bin/deploy.sh" "$hang_migrate"
  until_true 40 migrating
  kill -9 "$(cat "$state/lock")"
  wait "$pid" 2>/dev/null
  expect 0 "triển khai lại current sau kill -9" "$bin/deploy.sh" "$(cat "$state/current")"
  same "container migrate còn sót đã bị xóa" "$(oneoff)" ""

  stub_docker "pg_dump" 'exec sleep 300'
  start env "PATH=$stub" "$bin/deploy.sh" "$v2"
  until_true 30 grep -q "Sao lưu" "$work/out"
  sleep 2
  kill -TERM "$pid"
  finish 30 1 "TERM lúc đang sao lưu"
  same "không còn bản chưa mã hóa" "$(find "$state" -name '*.dump' | wc -l | tr -d ' ')" 0
  start env "PATH=$stub" DUMP_TIMEOUT=2 "$bin/backup.sh"
  finish 30 1 "pg_dump quá thời hạn"
  lock_is_free "khóa đã nhả sau khi pg_dump quá hạn"

  # Registry nhận kết nối nhưng không trả lời.
  hung=coffee-pos-$run-hung
  docker run -d --name "$hung" -p 127.0.0.1::5000 --tmpfs /var/lib/registry "$registry_image" >/dev/null
  hung=localhost:$(docker port "$hung" 5000/tcp | sed -n '1s/.*://p')/coffee-pos-server
  docker pause "coffee-pos-$run-hung" >/dev/null
  sed -i.bak "s|^SERVER_IMAGE_REPO=.*|SERVER_IMAGE_REPO=$hung|" "$state/env"
  start env PULL_TIMEOUT=3 "$bin/deploy.sh" "$hung@${v2#*@}"
  finish 30 1 "registry không trả lời"
  start "$bin/deploy.sh" "$hung@${v2#*@}"
  until_true 20 grep -q "Tải $hung" "$work/out"
  sleep 1
  ids=$(tree "$pid")
  kill -9 "$pid"
  wait "$pid" 2>/dev/null
  lock_is_free "tiến trình con không giữ khóa khi script bị kill -9"
  same "tiến trình con tự dừng khi script bị kill -9" "$(until_true 15 none_alive && echo hết)" hết
  write_env "$work/target"

  stub_docker "up -d --no-deps server" "exit 0"
  expect 1 "server không được thay thì không coi là thành công" env "PATH=$stub" "$bin/deploy.sh" "$v2"
  same "current đúng với bản đang chạy" "$(cat "$state/current") $(version)" "$v1 1.0.0"

  : >"$state/deploy.log"
  start "$bin/deploy.sh" "$v2"
  until_true 60 grep -q "Đổi sang bản mới" "$state/deploy.log"
  kill -HUP "$pid"
  kill -TERM "$pid"
  kill -INT "$pid"
  finish 60 0 "tín hiệu lúc đang đổi bản bị bỏ qua"
  same "bản 2 phục vụ" "$(version) $(cat "$state/current")" "2.0.0 $v2"
  expect 0 "migration bị nghẽn trước đó giờ chạy được" "$bin/deploy.sh" "$locking"
  same "bản có migration phục vụ" "$(version)" 3.0.0
}

# Lệnh migrate bị cắt ngang đúng lúc Docker đang tạo hoặc bật container: khi script kết thúc, không migration nào
# còn chạy hay sẽ chạy.
part_late() {
  local pid stub proxy='' events=$work/events file hold
  oneoff() { container server -a --filter label=com.docker.compose.oneoff=True | xargs; }
  # slow <create|start>: DOCKER_HOST của lệnh sau trỏ vào slowdocker, nó giữ yêu cầu đó đến sau lần liệt kê kế tiếp.
  slow() {
    [ -z "$proxy" ] || { kill "$proxy"; wait "$proxy" 2>/dev/null; }
    rm -f "$work/d.sock"
    slowdocker "$work/d.sock" "$docker_socket" "$1" >"$events" 2>&1 &
    proxy=$!
    until_true 5 test -S "$work/d.sock"
  }
  # held <tên>: chờ đến khi yêu cầu bị giữ. Script kết thúc trước lúc đó thì phần còn lại không thử được gì.
  held() {
    held_or_ended() { grep -q '^giữ' "$events" || ! kill -0 "$pid"; }
    until_true 60 held_or_ended
    if grep -q '^giữ' "$events"; then return; fi
    bad "$1: không có yêu cầu nào bị giữ"
    tail -n 25 "$work/out" "$state/deploy.log" "$events" | sed 's/^/        /'
  }
  # settled <create|start> <tên>: Docker đã làm nốt yêu cầu bị giữ mà không còn container nào.
  settled() {
    same "$2: yêu cầu đến sau khi client đã ngắt" \
      "$(until_true 10 grep -q "^xong $1" "$events" && grep -c "client đã ngắt" "$events")" 1
    same "$2: không còn container migrate" "$(oneoff)" ""
  }
  client_started() { [ -s "$work/client" ]; }
  client_state() { if kill -0 "$(cat "$work/client")" 2>/dev/null; then echo sống; else echo chết; fi; }
  write_env "$work/target"
  expect 0 "chuẩn bị" "$bin/deploy.sh" "$v1"
  seed
  expect 0 "sao lưu" "$bin/backup.sh"
  file=$(find "$work/target" -name '*Z.dump.age')
  age -d -i "$tmp/key" "$file" >"$work/plain"

  # "compose run --rm" cũng có thể đang xóa container đó; khi ấy Docker từ chối docker rm dù chưa xóa xong.
  stub_docker "rm -f" "if mkdir '$work/refused' 2>/dev/null; then
    echo 'Error response from daemon: removal of container is already in progress' >&2; exit 1; fi"
  slow create
  start env "PATH=$stub" "DOCKER_HOST=unix://$work/d.sock" MIGRATE_TIMEOUT=8 "$bin/deploy.sh" "$hang_late"
  finish 60 1 "hết hạn lúc Docker đang tạo container"
  same "lần xóa đầu bị từ chối" "$([ -d "$work/refused" ] && echo có)" có
  lacks "không cảnh báo khi cuối cùng đã xóa được" "Cảnh báo"
  settled create "hết hạn"

  for hold in create start; do
    slow "$hold"
    start env "DOCKER_HOST=unix://$work/d.sock" "$bin/deploy.sh" "$hang_late"
    held "TERM, $hold"
    kill -TERM "$pid"
    finish 40 1 "TERM lúc Docker đang $hold"
    settled "$hold" "TERM, $hold"
  done

  # Client không nghe TERM.
  stub_docker "run --rm --no-deps" \
    "trap '' TERM; echo \$\$ >'$work/client'; while :; do sleep 0.2; done"
  start env "PATH=$stub" MIGRATE_TIMEOUT=2 "$bin/deploy.sh" "$hang_late"
  finish 60 1 "hết hạn mà client không nghe TERM"
  same "hết hạn: client đã chết trước khi script báo lỗi" "$(client_state)" chết

  rm -f "$work/client"
  start env "PATH=$stub" "$bin/deploy.sh" "$hang_late"
  until_true 40 client_started
  kill -9 "$pid"
  wait "$pid" 2>/dev/null
  expect 0 "triển khai lại ngay sau kill -9" "$bin/deploy.sh" "$v1"
  same "kill -9: client của lượt trước đã chết trước khi lượt sau migrate" "$(client_state)" chết

  # restore.sh dùng image trong current để migrate.
  cp "$state/current" "$work/current"
  echo "$hang_late" >"$state/current"
  slow create
  start env "DOCKER_HOST=unix://$work/d.sock" "$bin/restore.sh" --confirm-overwrite "$work/plain"
  held "restore.sh"
  kill -TERM "$pid"
  finish 40 1 "restore.sh bị TERM lúc Docker đang create"
  settled create "restore.sh"
  cp "$work/current" "$state/current"
  same "restore.sh dừng thì dữ liệu còn nguyên" "$(counts) $(version)" "3 5 1.0.0"
  same "restore.sh dừng thì database tạm đã bị xóa" \
    "$(sql "SELECT count(*) FROM pg_database WHERE datname = 'coffee_restore'" postgres)" 0
  kill "$proxy"
}

# Kho tương thích S3 cục bộ, không gọi dịch vụ ngoài. Phần này cũng dùng HTTPS, chứng chỉ do Caddy tự ký.
part_s3() {
  local store=$work/store ip https
  mkdir -p "$store/bucket"
  docker run -d --name "coffee-pos-$run-s3-store" -v "$store:/data" "$rclone_image" \
    serve s3 --addr :9000 --auth-key test-id,test-secret /data >/dev/null
  ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "coffee-pos-$run-s3-store")
  write_env s3://bucket/nightly localhost
  cat >>"$state/env" <<ENV
BACKUP_S3_ENDPOINT=http://$ip:9000
BACKUP_S3_REGION=us-east-1
BACKUP_S3_ACCESS_KEY_ID=test-id
BACKUP_S3_SECRET_ACCESS_KEY=sai
ENV
  expect 0 "chuẩn bị" "$bin/deploy.sh" "$v1"
  https=$(port 443)
  same "HSTS một năm trên HTTPS, không gồm tên miền con" \
    "$(curl -sk -m 5 -o /dev/null -D - --resolve "localhost:$https:127.0.0.1" "https://localhost:$https/healthz" |
      tr -d '\r' | sed -n 's/^strict-transport-security: //Ip')" max-age=31536000
  seed

  old_backups "$store/bucket/nightly" 10
  echo khác >"$store/bucket/nightly/coffee-pos-$COFFEE_ENV-2-20200101T000000Z.dump.age"
  expect 1 "bí mật S3 sai" "$bin/backup.sh"
  same "lỗi thì giữ bản cũ" "$(backups "$store/bucket")" 11
  same "bí mật không hiện ra" "$(grep -c 'sai$' "$work/out")" 0

  sed -i.bak 's/^BACKUP_S3_SECRET_ACCESS_KEY=.*/BACKUP_S3_SECRET_ACCESS_KEY=test-secret/' "$state/env"
  expect 0 "sao lưu lên S3" "$bin/backup.sh"
  same "vẫn giữ 7 bản, và file của môi trường khác" "$(backups "$store/bucket")" 8
  same "bản mới giải mã được" \
    "$(find "$store/bucket" -name "*-$(date -u +%Y)*" -exec age -d -i "$tmp/key" {} \; | head -c 5)" PGDMP
  sql "DELETE FROM products; DELETE FROM users"
  expect 1 "database mất hết dữ liệu thì báo lỗi" "$bin/backup.sh"
}

# --- Chuẩn bị: registry cục bộ, vì digest chỉ có khi image đã được đẩy lên registry.

mkdir -p "$tmp/tools" "$COFFEE_ROOT"
# Luôn dùng cùng phiên bản với gói apt của Debian 13, vì bản mới hơn tạo loại khóa mà nó không đọc được.
GOBIN=$tmp/tools CGO_ENABLED=0 go install filippo.io/age/cmd/age@v1.2.1 filippo.io/age/cmd/age-keygen@v1.2.1
CGO_ENABLED=0 go build -o "$tmp/tools/slowdocker" "$root/deploy/test/slowdocker/main.go"
docker_socket=${DOCKER_HOST:-$(docker context inspect -f '{{.Endpoints.docker.Host}}')}
docker_socket=${docker_socket#unix://}
export PATH=$tmp/tools:$PATH
age-keygen -o "$tmp/key" 2>/dev/null
recipient=$(age-keygen -y "$tmp/key")

docker run -d --name "coffee-pos-$run-registry" -p 127.0.0.1::5000 --tmpfs /var/lib/registry "$registry_image" >/dev/null
repo=localhost:$(docker port "coffee-pos-$run-registry" 5000/tcp | sed -n '1s/.*://p')/coffee-pos-server
until_true 10 curl -fs -m 2 -o /dev/null "http://${repo%/*}/v2/"

# push <tag>: in ra image@digest rồi xóa bản cục bộ, để deploy.sh phải tự tải.
push() {
  local ref
  docker push -q "$repo:$1" >/dev/null
  ref=$(docker inspect -f '{{range .RepoDigests}}{{println .}}{{end}}' "$repo:$1" | sed -n "\|^$repo@|{p;q;}")
  docker image rm "$repo:$1" >/dev/null
  echo "$ref"
}
build_real() { docker build -q -f "$root/server/Dockerfile" --build-arg "VERSION=$2" -t "$1" "$root" >/dev/null; }
# build_test <tag> <target trong deploy/test/Dockerfile> [tham số...]
build_test() {
  local tag=$1 target=$2
  shift 2
  docker build -q --target "$target" --build-arg "BASE=$repo:base" --build-arg "POSTGRES=$postgres_image" \
    "$@" -t "$repo:$tag" "$root/deploy/test" >/dev/null
}

# parallel <lệnh...>: chạy nền; wait_all lỗi khi có lệnh lỗi.
build_jobs=''
parallel() {
  "$@" &
  build_jobs="$build_jobs $!"
}
wait_all() {
  local pid status=0
  for pid in $build_jobs; do wait "$pid" || status=1; done
  build_jobs=''
  return "$status"
}

# Tải trước các image mà mọi phần cùng dùng.
for image in "$postgres_image" "$rclone_image" "$(sed -n 's/^    image: \(caddy:.*\)/\1/p' "$root/deploy/compose.yaml")"; do
  parallel docker pull -q "$image" >/dev/null
done
parallel build_test host host
build_real "$repo:base" 1.0.0
docker push -q "$repo:base" >/dev/null
if [ "$TEST_SERVER" = real ]; then
  parallel build_real "$repo:v1" 1.0.0
  parallel build_real "$repo:v2" 2.0.0
else
  parallel build_test v1 server --build-arg FAKE_VERSION=1.0.0
  parallel build_test v2 server --build-arg FAKE_VERSION=2.0.0
fi
# Thêm một migration cần khóa bảng products.
mkdir "$tmp/locking"
git -C "$root" ls-files -co --exclude-standard -z api server .dockerignore | (cd "$root" && xargs -0 tar -cf -) | tar -xf - -C "$tmp/locking"
printf '%s\n' '-- +goose Up' 'ALTER TABLE products ADD COLUMN test_only integer;' \
  >"$tmp/locking/server/internal/platform/db/migrations/99999_test_only.sql"
parallel docker build -q -f "$tmp/locking/server/Dockerfile" --build-arg VERSION=3.0.0 -t "$repo:locking" "$tmp/locking" >/dev/null
parallel build_test hang-migrate server --build-arg FAKE_MIGRATE=hang
# Phần late cần image riêng: hai phần cùng tải và xóa một image thì lệnh tải có lúc báo "content digest not found".
parallel build_test hang-late server --build-arg FAKE_MIGRATE=hang --build-arg FAKE_VERSION=late
parallel build_test broken server --build-arg FAKE_READYZ=fail
parallel build_test bad-migrate server --build-arg FAKE_MIGRATE=fail
parallel build_test pg99 postgres --build-arg FAKE_MAJOR=99
parallel build_test pgbad postgres-broken
wait_all
v1=$(push v1) v2=$(push v2) broken=$(push broken) bad_migrate=$(push bad-migrate)
locking=$(push locking) hang_migrate=$(push hang-migrate) hang_late=$(push hang-late)

# --- Chạy song song, in kết quả theo thứ tự.

run_part() {
  trap - EXIT INT TERM HUP
  # Lỗi ngoài expect không dừng phần này, nhưng luôn làm nó thất bại qua các bước sau.
  set +e
  failed=0
  work=$tmp/work-$1
  export COFFEE_ENV=$run-$1
  state=$COFFEE_ROOT/$COFFEE_ENV
  mkdir -p "$work"
  SECONDS=0
  "part_$1"
  echo "$failed" >"$work/result"
  echo "      $1: $SECONDS giây"
}

# Mỗi phần có nhóm tiến trình riêng, để cleanup dừng được cả các tiến trình con.
set -m
for part in $parts; do
  run_part "$part" >"$tmp/$part.log" 2>&1 </dev/null &
  jobs_started="$jobs_started $!"
done
set +m
wait
status=0
for part in $parts; do
  echo "== $part (server: $TEST_SERVER)"
  cat "$tmp/$part.log"
  [ "$(cat "$tmp/work-$part/result" 2>/dev/null)" = 0 ] || status=1
done
[ "$status" = 0 ] || echo "deploy_test.sh: có phần thất bại" >&2
exit "$status"
