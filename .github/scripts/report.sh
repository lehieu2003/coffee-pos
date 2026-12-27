# shellcheck shell=bash
# Báo kết quả ra log và bản tóm tắt của GitHub Actions. Chỉ để source.

summary() { printf '%s\n\n' "$*" >>"${GITHUB_STEP_SUMMARY:-/dev/null}"; }

# error|warning|notice <tiêu đề> <nội dung một dòng>
error() { echo "::error title=$1::$2"; summary "❌ **$1.** $2"; }
warning() { echo "::warning title=$1::$2"; summary "⚠️ **$1.** $2"; }
notice() { echo "::notice title=$1::$2"; summary "✅ **$1.** $2"; }
