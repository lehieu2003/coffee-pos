#!/usr/bin/env bash
# Kiểm tra nâng cấp được từ commit gốc và quay lại được mà không cần đảo database:
#   1. migrate bằng code của commit gốc, rồi bằng code đang có;
#   2. chạy migrate của commit gốc trên schema mới;
#   3. chạy test của commit gốc với migration đang có, để biết câu SQL của bản cũ còn chạy được;
#   4. chạy serve của commit gốc trên schema mới, /readyz phải trả 200.
# Phần nào commit gốc chưa có lệnh thì bỏ qua. Cần Docker và Go.
# Cách dùng: migrations-compatible.sh <commit gốc>
set -euo pipefail

base=$1
root=$(cd "$(dirname "$0")/../.." && pwd)

git -C "$root" rev-parse --quiet --verify "$base^{commit}" >/dev/null || {
  echo "Không phải commit: '$base'" >&2
  exit 2
}

tmp=$(mktemp -d)
container=''
server=''

cleanup() {
  if [ -n "$server" ]; then
    # Bản cũ có thể không dừng khi nhận SIGTERM.
    kill -9 "$server" 2>/dev/null || true
    wait "$server" 2>/dev/null || true
  fi
  if [ -n "$container" ]; then docker rm -f -v "$container" >/dev/null 2>&1 || true; fi
  rm -rf "$tmp"
}
trap cleanup EXIT

fail() {
  echo "LỖI     $1" >&2
  exit 1
}

# Lệnh chưa có thì coffee-server in cách dùng và thoát 2. Lỗi khác không được coi là chưa có lệnh.
missing_command() {
  [ "$1" = 2 ] && grep -q '^Cách dùng:' "$tmp/log"
}

mkdir "$tmp/base"
git -C "$root" archive "$base" api server | tar -x -C "$tmp/base"
container=$(docker run -d --rm -p 127.0.0.1::5432 --tmpfs /var/lib/postgresql \
  -e POSTGRES_HOST_AUTH_METHOD=trust postgres:18)
(cd "$tmp/base/server" && go build -o "$tmp/server-base" ./cmd/coffee-server)
(cd "$root/server" && go build -o "$tmp/server-head" ./cmd/coffee-server)

# Dùng TCP, vì lúc khởi tạo PostgreSQL chỉ nghe trên socket.
for ((i = 0; ; i++)); do
  if docker exec "$container" pg_isready -q -h 127.0.0.1; then break; fi
  if [ "$i" -ge 60 ]; then
    docker logs "$container" >&2
    fail "PostgreSQL không khởi động được"
  fi
  sleep 1
done
address=$(docker port "$container" 5432/tcp)
export DATABASE_URL="postgres://postgres@$address/postgres?sslmode=disable"

has_migrate=true
status=0
"$tmp/server-base" migrate >"$tmp/log" 2>&1 || status=$?
if missing_command "$status"; then
  echo "bỏ qua  commit gốc chưa có lệnh migrate"
  has_migrate=false
elif [ "$status" != 0 ]; then
  cat "$tmp/log" >&2
  fail "migrate của commit gốc trên database trống"
else
  echo "ok      migrate của commit gốc trên database trống"
fi

"$tmp/server-head" migrate || fail "migrate của code mới"
echo "ok      migrate của code mới"

if [ "$has_migrate" = true ]; then
  "$tmp/server-base" migrate || fail "migrate của commit gốc trên schema mới"
  echo "ok      migrate của commit gốc trên schema mới"

  # Binary của commit gốc đã build xong, nên thay migration trong cây này không ảnh hưởng đến nó.
  migrations=server/internal/platform/db/migrations
  base_migrations=$migrations
  # Commit gốc có thể còn để migration ở chỗ cũ, trước khi server chia lớp.
  if [ -d "$tmp/base/server/internal/db/migrations" ]; then base_migrations=server/internal/db/migrations; fi
  rm -rf "${tmp:?}/base/$base_migrations"
  cp -R "$root/$migrations" "$tmp/base/$base_migrations"
  (cd "$tmp/base/server" && env -u DATABASE_URL go test -count=1 ./internal/...) >"$tmp/log" 2>&1 || {
    cat "$tmp/log" >&2
    fail "test của commit gốc trên schema mới"
  }
  echo "ok      test của commit gốc trên schema mới"
fi

port=$((20000 + RANDOM % 20000))
LISTEN_ADDR=127.0.0.1:$port "$tmp/server-base" serve >"$tmp/log" 2>&1 &
server=$!
for ((i = 0; i < 30; i++)); do
  if ! kill -0 "$server" 2>/dev/null; then
    status=0
    wait "$server" || status=$?
    server=''
    if missing_command "$status"; then
      echo "bỏ qua  commit gốc chưa có lệnh serve"
      exit 0
    fi
    cat "$tmp/log" >&2
    fail "serve của commit gốc dừng trên schema mới, mã thoát $status"
  fi
  code=$(curl -s -m 2 -o /dev/null -w '%{http_code}' "http://127.0.0.1:$port/readyz" || true)
  if [ "$code" = 200 ]; then
    echo "ok      serve của commit gốc trên schema mới, /readyz trả 200"
    exit 0
  fi
  sleep 1
done
cat "$tmp/log" >&2
fail "/readyz của commit gốc không trả 200 trên schema mới"
