#!/usr/bin/env bash
# Test deploy.sh, backup.sh và restore.sh trên Docker cục bộ. Cần Docker và Go (hoặc age có sẵn).
#
#   TEST_SERVER=fake   server giả chỉ có /healthz, /readyz, /v1/meta (mặc định); migrate vẫn là lệnh thật
#   TEST_SERVER=real   coffee-server thật
#   deploy_test.sh deploy s3   chỉ chạy các phần đó, trong args, deploy, backup, s3
#
# Các phần chạy song song, mỗi phần một project Compose và cổng ngẫu nhiên trên 127.0.0.1.
# Mọi container, volume, image và file tạm do test tạo được dọn khi kết thúc.
set -euo pipefail

TEST_SERVER=${TEST_SERVER:-fake}
case $TEST_SERVER in fake | real) ;; *) echo "TEST_SERVER phải là fake hoặc real" >&2; exit 2 ;; esac

root=$(cd "$(dirname "$0")/../.." && pwd)
bin=$root/deploy/bin
run=t$$
registry_image=registry:3.1.5@sha256:b16f50434f3fc0f545c4b340b166b0d80f229c027859729bff1407396d006586
# shellcheck disable=SC2016 # sed đọc nguyên văn.
rclone_image=$(sed -n 's/^rclone_image=//p' "$bin/common.sh" 2>/dev/null || true)
parts=${*:-args deploy backup s3}

tmp=$(mktemp -d)
tmp=$(cd "$tmp" && pwd -P)
export COFFEE_ROOT=$tmp/opt LOCK_TIMEOUT=60
unset COFFEE_ENV COFFEE_LOCK_HELD SERVER_IMAGE SERVER_IMAGE_REPO

cleanup() {
  local status=$? part ids
  trap '' INT TERM
  # shellcheck disable=SC2046 # Danh sách PID.
  kill $(jobs -p) 2>/dev/null || true
  wait 2>/dev/null || true
  for part in $parts; do
    ids=$(docker ps -aq --filter "label=com.docker.compose.project=coffee-pos-$run-$part")
    # shellcheck disable=SC2086 # Danh sách ID.
    [ -z "$ids" ] || docker rm -fv $ids >/dev/null 2>&1 || true
    ids=$(docker volume ls -q --filter "label=com.docker.compose.project=coffee-pos-$run-$part")
    # shellcheck disable=SC2086
    [ -z "$ids" ] || docker volume rm -f $ids >/dev/null 2>&1 || true
    ids=$(docker network ls -q --filter "label=com.docker.compose.project=coffee-pos-$run-$part")
    # shellcheck disable=SC2086
    [ -z "$ids" ] || docker network rm $ids >/dev/null 2>&1 || true
  done
  docker rm -fv "coffee-pos-$run-registry" "coffee-pos-$run-s3-store" >/dev/null 2>&1 || true
  if [ -n "${repo:-}" ]; then
    ids=$(docker image ls -q --filter "reference=$repo" | sort -u)
    # shellcheck disable=SC2086
    [ -z "$ids" ] || docker image rm -f $ids >/dev/null 2>&1 || true
  fi
  rm -rf "$tmp"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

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

# write_env <đích sao lưu>
write_env() {
  mkdir -p "$state"
  cat >"$state/env" <<ENV
SERVER_IMAGE_REPO=$repo
SITE_ADDRESS=:80
HTTP_PORT=127.0.0.1:
HTTPS_PORT=127.0.0.1:
POSTGRES_PASSWORD=test-only
BACKUP_AGE_RECIPIENT=$recipient
BACKUP_TARGET=$1
ENV
}

container() {
  docker ps -q --filter "label=com.docker.compose.project=coffee-pos-$COFFEE_ENV" \
    --filter "label=com.docker.compose.service=$1"
}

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

get() {
  local path=$1
  shift
  curl -fsS -m 5 "$@" "http://$(docker port "$(container caddy)" 80/tcp | head -1)$path"
}
version() { get /v1/meta | sed -n 's/.*"version":"\([^"]*\)".*/\1/p'; }
backups() { find "$1" -name '*.dump.age' | wc -l | tr -d ' '; }

old_backup() {
  mkdir -p "$1"
  echo cũ >"$1/coffee-pos-$COFFEE_ENV-20200101T000000Z.dump.age"
  touch -t 202001010000 "$1/coffee-pos-$COFFEE_ENV-20200101T000000Z.dump.age"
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
  cd "$work"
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
  expect 2 "khóa SSH giới hạn lệnh không chạy được lệnh khác" \
    env SSH_ORIGINAL_COMMAND='$(touch pwned); touch pwned' sh -c "'$bin/deploy.sh' \"\$SSH_ORIGINAL_COMMAND\""

  same "không chạy docker" "$([ -e "$work/docker-called" ] && echo có || echo không)" không
  same "không chạy lệnh chèn vào" "$([ -e "$work/pwned" ] && echo có || echo không)" không
  same "không đổi file" "$(find "$state" | sort)" "$before"

  mkdir -p "$COFFEE_ROOT/production"
  sed '/^BACKUP_TARGET=/d' "$state/env" >"$COFFEE_ROOT/production/env"
  expect lỗi "production thiếu đích sao lưu" env COFFEE_ENV=production "$bin/backup.sh"
  same "lỗi nêu tên biến" "$(grep -c BACKUP_TARGET "$work/out")" 1
  expect 2 "production thiếu đích thì không triển khai" \
    env COFFEE_ENV=production "$bin/deploy.sh" "$repo@sha256:$hex"
  same "chưa chạy docker" "$([ -e "$work/docker-called" ] && echo có || echo không)" không
}

part_deploy() {
  local id holder missing caddy_ip
  write_env "$work/target"

  expect 1 "lần đầu lỗi, chưa có bản trước" env READY_TIMEOUT=2 "$bin/deploy.sh" "$broken"
  same "không để lại bản lỗi" "$(container server)$(cat "$state/current" 2>/dev/null)" ""

  expect 0 "triển khai lần đầu" "$bin/deploy.sh" "$v1"
  same "bản 1 phục vụ" "$(version)" 1.0.0
  same "current là bản 1" "$(cat "$state/current")" "$v1"
  same "chỉ Caddy mở cổng" "$(docker ps --filter "label=com.docker.compose.project=coffee-pos-$COFFEE_ENV" \
    --format '{{.Label "com.docker.compose.service"}} {{.Ports}}' | sed -n 's/^\([a-z]*\) .*->.*/\1/p')" caddy
  same "server không chạy bằng root" "$(docker inspect -f '{{.Config.User}}' "$(container server)")" 65532
  same "mọi container có giới hạn CPU và RAM" "$(docker inspect -f '{{if and .HostConfig.Memory .HostConfig.NanoCpus}}ok{{end}}' \
    "$(container server)" "$(container postgres)" "$(container caddy)" | xargs)" "ok ok ok"
  # Các dải mạng riêng nằm trong TRUSTED_PROXIES của compose.yaml.
  caddy_ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$(container caddy)")
  same "server tin địa chỉ của Caddy" \
    "$(grep -Eq '^(10|172\.(1[6-9]|2[0-9]|3[01])|192\.168)\.' <<<"$caddy_ip" && echo có || echo "$caddy_ip")" có
  if [ "$TEST_SERVER" = fake ]; then
    same "Caddy bỏ X-Forwarded-For do client gửi" \
      "$(get /forwarded-for -H 'X-Forwarded-For: 203.0.113.9' | grep -Ec '^\[[0-9a-f.:]+\]$')" 1
    same "địa chỉ giả không đến server" "$(get /forwarded-for -H 'X-Forwarded-For: 203.0.113.9' | grep -c 203.0.113.9)" 0
  fi
  seed

  expect 0 "triển khai bản 2" "$bin/deploy.sh" "$v2"
  same "bản 2 phục vụ" "$(version)" 2.0.0
  same "current là bản 2" "$(cat "$state/current")" "$v2"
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
  while [ ! -e "$work/held" ] && kill -0 "$holder" 2>/dev/null; do sleep 0.1; done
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

part_backup() {
  local target=$work/target file rows
  write_env "$target"
  expect 0 "chuẩn bị" "$bin/deploy.sh" "$v1"
  seed

  old_backup "$target"
  echo khác >"$target/ghi-chu.txt"
  touch -t 202001010000 "$target/ghi-chu.txt"
  sed -i.bak "s/^BACKUP_AGE_RECIPIENT=.*/BACKUP_AGE_RECIPIENT=age1sai/" "$state/env"
  expect lỗi "khóa công khai sai" "$bin/backup.sh"
  sed -i.bak "/^BACKUP_AGE_RECIPIENT=/d" "$state/env"
  expect lỗi "thiếu khóa công khai" "$bin/backup.sh"
  write_env /dev/null/target
  expect lỗi "đích không ghi được" "$bin/backup.sh"
  write_env "$target"
  same "lỗi thì giữ bản cũ" "$(backups "$target")" 1

  expect 0 "sao lưu" "$bin/backup.sh"
  same "xóa bản quá 30 ngày, giữ bản mới" "$(backups "$target")" 1
  file=$(find "$target" -name '*.dump.age')
  same "giữ file không phải bản sao lưu" "$(cat "$target/ghi-chu.txt")" khác
  same "bản sao lưu đã mã hóa" "$(head -c 21 "$file")" age-encryption.org/v1
  same "giải mã ra bản pg_dump" "$(age -d -i "$tmp/key" "$file" | head -c 5)" PGDMP
  same "không còn file chưa mã hóa" "$(find "$state" -name '*.dump' | wc -l | tr -d ' ')" 0

  expect lỗi "không ghi đè khi thiếu cờ" "$bin/restore.sh" --identity "$tmp/key" "$file"
  same "dữ liệu còn nguyên" "$(counts)" "3 5"

  sql "DELETE FROM products; UPDATE users SET active = false"
  age -d -i "$tmp/key" "$file" >"$work/plain"
  head -c "$(($(wc -c <"$work/plain") - 200))" "$work/plain" >"$work/truncated"
  expect lỗi "từ chối bản bị cắt cụt" "$bin/restore.sh" --confirm-overwrite "$work/truncated"
  : >"$work/empty"
  expect lỗi "từ chối bản rỗng" "$bin/restore.sh" --confirm-overwrite "$work/empty"
  same "bản hỏng không đụng dữ liệu" "$(counts)" "3 0"

  expect 0 "khôi phục có cờ, đọc từ stdin" "$bin/restore.sh" --confirm-overwrite - <"$work/plain"
  same "số nhân viên và món khớp" "$(counts)" "3 5"
  same "server phục vụ lại" "$(version)" 1.0.0
  rows=$(sql "SELECT datname FROM pg_database WHERE datname LIKE 'coffee_before_%'" postgres)
  same "giữ lại database cũ" "$(sql "SELECT count(*) FROM products" "${rows:-coffee}")" 0

  # Mất hẳn database.
  docker stop "$(container server)" >/dev/null
  sql "DROP DATABASE coffee WITH (FORCE)" postgres
  expect 0 "khôi phục sau khi mất database" "$bin/restore.sh" --identity "$tmp/key" "$file"
  same "số nhân viên và món khớp" "$(counts)" "3 5"
  same "server phục vụ lại" "$(version)" 1.0.0

  docker stop "$(container server)" >/dev/null
  sql "DROP DATABASE coffee WITH (FORCE)" postgres
  sql "CREATE DATABASE coffee" postgres
  old_backup "$target"
  expect lỗi "database rỗng" "$bin/backup.sh"
  same "lỗi thì giữ mọi bản cũ" "$(backups "$target")" 2
}

# Kho tương thích S3 cục bộ, không gọi dịch vụ ngoài.
part_s3() {
  local store=$work/store ip
  mkdir -p "$store/bucket"
  docker run -d --name "coffee-pos-$run-s3-store" -v "$store:/data" "$rclone_image" \
    serve s3 --addr :9000 --auth-key test-id,test-secret /data >/dev/null
  ip=$(docker inspect -f '{{.NetworkSettings.IPAddress}}{{range .NetworkSettings.Networks}} {{.IPAddress}}{{end}}' \
    "coffee-pos-$run-s3-store" 2>/dev/null || docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' "coffee-pos-$run-s3-store")
  ip=$(xargs <<<"$ip" | cut -d' ' -f1)
  write_env s3://bucket/nightly
  cat >>"$state/env" <<ENV
BACKUP_S3_ENDPOINT=http://$ip:9000
BACKUP_S3_REGION=us-east-1
BACKUP_S3_ACCESS_KEY_ID=test-id
BACKUP_S3_SECRET_ACCESS_KEY=sai
ENV
  expect 0 "chuẩn bị" "$bin/deploy.sh" "$v1"
  seed
  old_backup "$store/bucket/nightly"
  expect lỗi "bí mật S3 sai" "$bin/backup.sh"
  same "lỗi thì giữ bản cũ" "$(backups "$store/bucket")" 1
  same "bí mật không hiện ra" "$(grep -c 'sai$' "$work/out")" 0

  sed -i.bak 's/^BACKUP_S3_SECRET_ACCESS_KEY=.*/BACKUP_S3_SECRET_ACCESS_KEY=test-secret/' "$state/env"
  expect 0 "sao lưu lên S3" "$bin/backup.sh"
  same "xóa bản quá 30 ngày, giữ bản mới" "$(backups "$store/bucket")" 1
  same "bản mới giải mã được" "$(find "$store/bucket" -name '*.dump.age' -exec age -d -i "$tmp/key" {} \; | head -c 5)" PGDMP
}

# --- Chuẩn bị: registry cục bộ, vì digest chỉ có khi image đã được đẩy lên registry.

[ -x "$bin/deploy.sh" ] || { echo "FAIL  chưa có $bin/deploy.sh" >&2; exit 1; }

mkdir -p "$tmp/tools" "$COFFEE_ROOT"
if ! command -v age >/dev/null || ! command -v age-keygen >/dev/null; then
  GOBIN=$tmp/tools CGO_ENABLED=0 go install filippo.io/age/cmd/age@v1.3.1 filippo.io/age/cmd/age-keygen@v1.3.1
  export PATH=$tmp/tools:$PATH
fi
age-keygen -o "$tmp/key" 2>/dev/null
recipient=$(age-keygen -y "$tmp/key")

docker run -d --name "coffee-pos-$run-registry" -p 127.0.0.1::5000 --tmpfs /var/lib/registry "$registry_image" >/dev/null
repo=localhost:$(docker port "coffee-pos-$run-registry" 5000/tcp | head -1 | sed 's/.*://')/coffee-pos-server
for ((i = 0; i < 50; i++)); do
  if curl -fs -m 2 "http://${repo%/*}/v2/" >/dev/null; then break; fi
  sleep 0.2
done

# push <tag>: in ra image@digest rồi xóa bản cục bộ, để deploy.sh phải tự tải.
push() {
  local ref
  docker push -q "$repo:$1" >/dev/null
  ref=$(docker inspect -f '{{range .RepoDigests}}{{println .}}{{end}}' "$repo:$1" | grep "^$repo@" | head -1)
  docker image rm "$repo:$1" >/dev/null
  echo "$ref"
}
build_real() { docker build -q -f "$root/server/Dockerfile" --build-arg "VERSION=$2" -t "$1" "$root" >/dev/null; }
build_fake() {
  local tag=$1
  shift
  docker build -q --build-arg "BASE=$repo:base" "$@" -t "$repo:$tag" "$root/deploy/test" >/dev/null
}

build_real "$repo:base" 1.0.0
docker push -q "$repo:base" >/dev/null
if [ "$TEST_SERVER" = real ]; then
  build_real "$repo:v1" 1.0.0
  build_real "$repo:v2" 2.0.0
else
  build_fake v1 --build-arg FAKE_VERSION=1.0.0
  build_fake v2 --build-arg FAKE_VERSION=2.0.0
fi
build_fake broken --build-arg FAKE_READYZ=fail
build_fake bad-migrate --build-arg FAKE_MIGRATE=fail
v1=$(push v1) v2=$(push v2) broken=$(push broken) bad_migrate=$(push bad-migrate)

# --- Chạy song song, in kết quả theo thứ tự.

run_part() (
  trap - EXIT INT TERM
  # Lỗi ngoài expect không dừng phần này, nhưng luôn làm nó thất bại qua các bước sau.
  set +e
  failed=0
  work=$tmp/work-$1
  export COFFEE_ENV=$run-$1
  state=$COFFEE_ROOT/$COFFEE_ENV
  mkdir -p "$work"
  "part_$1"
  echo "$failed" >"$work/result"
)

for part in $parts; do run_part "$part" >"$tmp/$part.log" 2>&1 & done
# Không dùng "wait" theo từng PID, vì kết quả nằm trong file.
wait
status=0
for part in $parts; do
  echo "== $part (server: $TEST_SERVER)"
  cat "$tmp/$part.log"
  [ "$(cat "$tmp/work-$part/result" 2>/dev/null)" = 0 ] || status=1
done
[ "$status" = 0 ] || echo "deploy_test.sh: có phần thất bại" >&2
exit "$status"
