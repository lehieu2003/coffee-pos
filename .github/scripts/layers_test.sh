#!/usr/bin/env bash
# Chứng minh các luật import của server trong .golangci.yml: chạy linter trên một module giả có những import cố ý sai.
# Module giả có tính năng "moi" chưa được nhắc đến ở đâu, nên cũng chứng minh module mới tự có luật.
# Cách dùng: layers_test.sh <lệnh golangci-lint>
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
app=github.com/lehieu2003/coffee-pos/server/internal
pgx=github.com/jackc/pgx/v5
uuid=github.com/google/uuid

cp "$root/.golangci.yml" "$tmp/"
mkdir -p "$tmp/server"
cd "$tmp/server"
printf 'module %s\n\ngo %s\n' "${app%/internal}" "$(awk '$1 == "go" { print $2 }' "$root/server/go.mod")" >go.mod

# stub <thư mục> <đường dẫn module>: thư viện giả, để không phải tải gì.
stub() {
  mkdir -p "$tmp/stub/$1"
  printf 'module %s\n' "$2" >"$tmp/stub/$1/go.mod"
  printf 'package stub\n' >"$tmp/stub/$1/stub.go"
  printf 'require %s v%s.0.0\nreplace %s => ../stub/%s\n' "$2" "$3" "$2" "$1" >>go.mod
}
stub pgx "$pgx" 5
stub uuid "$uuid" 1
mkdir "$tmp/stub/pgx/pgxpool"
printf 'package pgxpool\n' >"$tmp/stub/pgx/pgxpool/pgxpool.go"

for dir in apierr audit auth work order modules/{moi,khac}/{model,business,repository} modules/khac/{business,repository}/nho transport/httpapi \
  platform/{moi,db,config,pgwork}; do
  mkdir -p "internal/$dir"
  printf 'package %s\n' "$(basename "$dir")" >"internal/$dir/doc.go"
done
mkdir -p cmd/coffee-server
printf 'package main\n\nfunc main() {}\n' >cmd/coffee-server/main.go

n=0
: >"$tmp/want"
# Các package được import đều là package khác package đang viết sai, để không thành vòng import mà trình biên dịch đã chặn.
# check <sai|đúng> <file, không có .go> <import>: mỗi ca là một file chỉ có một import.
check() {
  local file
  n=$((n + 1))
  case $2 in
    *_test) file=${2%_test}_${n}_test.go ;;
    *) file=$2_$n.go ;;
  esac
  printf 'package %s\n\nimport _ "%s"\n' "$(sed -n 's/^package //p' "$(dirname "$file")"/*.go | head -1)" "$3" >"$file"
  printf '%s\t%s\t%s\n' "$1" "server/$file" "$3" >>"$tmp/want"
}

m=internal/modules/moi
check sai $m/model/a "$pgx"
check sai $m/model/a net/http
check sai $m/model/a database/sql
check sai $m/model/a "$app/work"
check sai $m/model/a "$app/platform/config"
check sai $m/model/a "$app/modules/khac/business"
check sai $m/model/a "$app/modules/khac/repository"
# Tách package con không lách được luật.
check sai $m/model/a "$app/modules/khac/business/nho"
check sai $m/business/a "$app/modules/khac/repository/nho"
check đúng $m/model/a "$uuid"
check đúng $m/model/a "$app/apierr"
check đúng $m/model/a "$app/modules/khac/model"
check đúng $m/model/a regexp

check sai $m/business/a "$pgx"
check sai $m/business/a "$pgx/pgxpool"
check sai $m/business/a net/http
check sai $m/business/a database/sql
check sai $m/business/a "$app/transport/httpapi"
check sai $m/business/a "$app/platform/db"
check sai $m/business/a "$app/audit"
check sai $m/business/a "$app/modules/khac/repository"
check đúng $m/business/a "$app/modules/moi/model"
check đúng $m/business/a "$app/modules/khac/business"
check đúng $m/business/a "$app/work"
check đúng $m/business/a "$app/apierr"
check đúng $m/business/a_test "$app/modules/khac/repository"
check đúng $m/business/a_test "$pgx/pgxpool"

check sai $m/repository/a net/http
check sai $m/repository/a "$app/transport/httpapi"
check đúng $m/repository/a "$pgx"
check đúng $m/repository/a "$app/modules/moi/business"
check đúng $m/repository/a "$app/modules/khac/repository"
check đúng $m/repository/a "$app/platform/pgwork"

check sai internal/transport/httpapi/a "$pgx"
check sai internal/transport/httpapi/a "$pgx/pgxpool"
check sai internal/transport/httpapi/a "$app/modules/khac/repository"
check đúng internal/transport/httpapi/a "$app/modules/khac/business"
check đúng internal/transport/httpapi/a "$app/modules/khac/model"
check đúng internal/transport/httpapi/a net/http

check sai internal/platform/moi/a "$app/modules/khac/model"
check sai internal/platform/moi/a "$app/transport/httpapi"
check sai internal/platform/moi/a "$app/order"
check đúng internal/platform/moi/a "$pgx"
check đúng internal/platform/moi/a "$app/work"

check sai internal/work/a "$pgx"
check sai internal/work/a "$app/platform/db"
check sai internal/apierr/a net/http
check đúng internal/work/a "$uuid"

check sai internal/order/a "$app/modules/khac/repository"
check đúng cmd/coffee-server/a "$app/modules/khac/repository"

status=0
GOFLAGS=-mod=mod "$@" run --enable-only depguard,revive --max-issues-per-linter 0 --max-same-issues 0 \
  --output.text.path "$tmp/got" --output.text.colors=false --output.text.print-issued-lines=false >"$tmp/log" 2>&1 || status=$?
# 1 là có lỗi lint; mã khác là linter không chạy được.
if [ "$status" != 1 ]; then
  cat "$tmp/log" "$tmp/got" >&2 || true
  echo "Linter thoát với mã $status, cần 1" >&2
  exit 1
fi

failed=0
while IFS=$'\t' read -r want file import; do
  got=đúng
  if grep -E "(^|/)${file#server/}:.*(depguard|revive)" "$tmp/got" >/dev/null; then got=sai; fi
  if [ "$got" != "$want" ]; then
    echo "FAIL  $file import $import: linter coi là $got, cần $want"
    failed=1
  fi
done <"$tmp/want"
if [ "$failed" != 0 ]; then
  cat "$tmp/got" "$tmp/log"
  exit 1
fi
echo "ok    $n ca import của các lớp"
