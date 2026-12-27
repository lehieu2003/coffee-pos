#!/usr/bin/env bash
# In mã các lỗ hổng đang được bỏ qua có thời hạn. Dùng chung cho Trivy và govulncheck.
# Danh sách: .github/vuln-ignore.txt. Thoát 2 khi có dòng thiếu hạn, thiếu lý do hoặc hạn quá 90 ngày.
set -euo pipefail

file=${VULN_IGNORE:-$(cd "$(dirname "$0")/.." && pwd)/vuln-ignore.txt}
line_pattern='^((CVE|GHSA|GO)-[A-Za-z0-9-]+)[[:space:]]+([0-9]{4}-[0-9]{2}-[0-9]{2})[[:space:]]+[^[:space:]]'
today=$(date -u +%F)
# GNU, rồi BSD.
limit=$(date -u -d '90 days' +%F 2>/dev/null || date -u -v +90d +%F)

status=0
while IFS= read -r line || [ -n "$line" ]; do
  [[ $line =~ ^[[:space:]]*(#|$) ]] && continue
  if ! [[ $line =~ $line_pattern ]]; then
    echo "vuln-ignore.txt sai định dạng, cần <mã> <YYYY-MM-DD> <lý do>: $line" >&2
    status=2
  elif [[ ${BASH_REMATCH[3]} > $limit ]]; then
    echo "vuln-ignore.txt có hạn quá 90 ngày: $line" >&2
    status=2
  elif [[ ${BASH_REMATCH[3]} < $today ]]; then
    echo "Đã hết hạn, không còn bỏ qua: $line" >&2
  else
    echo "${BASH_REMATCH[1]}"
  fi
done <"$file"
exit "$status"
