#!/usr/bin/env bash
# Kiểm tra staging từ Internet: /readyz trả lời và getMeta báo đúng commit vừa triển khai.
# Biến môi trường: URL, COMMIT, SMOKE_TIMEOUT (giây, mặc định 180, đủ để Caddy xin chứng chỉ lần đầu).
# Không in URL hay lỗi của curl, vì log của repo công khai ai cũng đọc được.
set -euo pipefail
# shellcheck source=.github/scripts/report.sh
. "$(dirname "$0")/report.sh"

url_pattern='^https://[A-Za-z0-9.-]+(:[0-9]+)?/?$'
if ! [[ ${URL:-} =~ $url_pattern ]]; then
  error "Chưa cấu hình xong" "STAGING_URL phải có dạng https://pos.example.com. Xem docs/runbooks/staging-setup.md."
  exit 1
fi
url=${URL%/}

get() { curl -fsS --proto '=https' --connect-timeout 5 --max-time 10 "$@" 2>/dev/null; }

deadline=$((SECONDS + ${SMOKE_TIMEOUT:-180}))
while true; do
  problem="/readyz không trả lời thành công qua HTTPS"
  if get -o /dev/null "$url/readyz"; then
    version=$(get "$url/v1/meta" | jq -r '.version | strings' 2>/dev/null) || version=''
    if [ "$version" = "$COMMIT" ]; then
      notice "Smoke test đạt" "Staging sẵn sàng và chạy đúng commit $COMMIT."
      exit 0
    fi
    # Chỉ in khi đúng là mã commit, vì đây là dữ liệu từ bên ngoài.
    [[ $version =~ ^[0-9a-f]{40}$ ]] || version="không rõ"
    problem="staging đang chạy commit khác ($version), cần $COMMIT"
  fi
  [ "$SECONDS" -lt "$deadline" ] || break
  sleep 5
done

error "Smoke test thất bại" "$problem. Kiểm tra DNS, chứng chỉ và docker logs của Caddy trên VPS. Nếu bản mới có lỗi, quay lại bản trước bằng lệnh dưới."
# shellcheck disable=SC2016 # Lệnh để người đọc chép, không chạy ở đây.
rollback='COFFEE_ENV=staging /opt/coffee-pos/bin/deploy.sh "$(cat /opt/coffee-pos/staging/previous)"'
echo "Quay lại bản trước, chạy trên VPS bằng người dùng deploy:"
echo "  $rollback"
summary "Quay lại bản trước, chạy trên VPS bằng người dùng \`deploy\`:"$'\n\n```sh\n'"$rollback"$'\n```'
exit 1
