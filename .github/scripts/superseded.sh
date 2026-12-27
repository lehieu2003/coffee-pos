#!/usr/bin/env bash
# In superseded=true khi trên main đã có commit mới hơn qua CI: commit đó có lượt triển khai riêng, nên
# lượt này phải nhường để bản cũ không đè lên bản mới. Đúng cả khi chạy lại một lượt cũ.
# Cách dùng: superseded.sh <commit>    (cần GH_TOKEN, GITHUB_REPOSITORY và lịch sử của main)
set -euo pipefail
# shellcheck source=.github/scripts/report.sh
. "$(dirname "$0")/report.sh"

commit=$1

# Hỏi GitHub trước rồi mới tải main, để mọi commit trong câu trả lời đều có trên máy.
passed=$(gh api --jq '.workflow_runs[].head_sha' \
  "repos/$GITHUB_REPOSITORY/actions/workflows/ci.yml/runs?branch=main&event=push&status=success&per_page=100") || {
  error "Không hỏi được GitHub" "Chưa triển khai gì. Chạy lại job này sau ít phút."
  exit 1
}
git fetch --quiet origin main
if ! git merge-base --is-ancestor "$commit" FETCH_HEAD; then
  error "Không triển khai" "Commit $commit không nằm trên main."
  exit 1
fi

later=$(git rev-list --first-parent "$commit..FETCH_HEAD")
newer=$(grep -m 1 -xF -e "$passed" <<<"$later" || true)
if [ -n "$newer" ]; then
  notice "Bỏ qua triển khai" "Commit mới hơn $newer đã qua CI và có lượt triển khai riêng." >&2
  echo "superseded=true"
else
  echo "superseded=false"
fi
