#!/bin/sh
# check-image-digests.sh 的測試：以暫存目錄的 fixture 驗證判斷邏輯。
# 用法：sh deploy/ci/test-check-image-digests.sh
set -u
here=$(cd "$(dirname "$0")" && pwd)
script="$here/check-image-digests.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
D=$(printf 'a%.0s' $(seq 1 64))
fail=0

# expect <名稱> <預期結束碼> <預期輸出片段（可空）> <檔案…>
expect() {
  name=$1 want=$2 frag=$3
  shift 3
  out=$(sh "$script" "$@" 2>&1)
  rc=$?
  if [ "$rc" -ne "$want" ]; then
    echo "FAIL: $name（結束碼 $rc，預期 $want）"; echo "$out"; fail=1; return
  fi
  if [ -n "$frag" ] && ! printf '%s' "$out" | grep -qF -- "$frag"; then
    echo "FAIL: $name（輸出缺少「$frag」）"; echo "$out"; fail=1; return
  fi
  echo "PASS: $name"
}

cat > "$tmp/ok.yaml" <<EOT
steps:
  - name: a
    image: alpine:3.21@sha256:$D
    commands:
      - echo image: not-an-image
  - name: b
    image: "docker:27.5.1-cli@sha256:$D"
  # image: commented:1
services:
  - name: db
    image: postgres:16@sha256:$D
EOT
expect "全部釘選" 0 "OK: 3" "$tmp/ok.yaml"

cat > "$tmp/bad.yaml" <<EOT
steps:
  - name: a
    image: alpine:3.21@sha256:$D
  - name: b
    image: curlimages/curl:8.11.1
EOT
expect "yaml 未釘選" 1 "$tmp/bad.yaml:5: curlimages/curl:8.11.1" "$tmp/bad.yaml"

cat > "$tmp/Dockerfile" <<EOT
FROM node:24-alpine AS deps
RUN true
FROM deps AS build
FROM scratch
FROM --platform=linux/amd64 golang:1.26@sha256:$D AS tool
FROM tool
EOT
expect "Dockerfile 未釘選" 1 "$tmp/Dockerfile:1: node:24-alpine" "$tmp/Dockerfile"

cat > "$tmp/Dockerfile.ok" <<EOT
FROM node:24-alpine@sha256:$D AS deps
FROM deps AS build
FROM scratch
FROM build
EOT
expect "前一階段與 scratch 放行" 0 "OK: 1" "$tmp/Dockerfile.ok"

cat > "$tmp/var.yml" <<'EOT'
services:
  api:
    image: ${LITTLEDUCK_API_IMAGE:?未設定}
EOT
expect "變數引用放行" 0 "OK: 0" "$tmp/var.yml"

short=$(printf 'a%.0s' $(seq 1 63))
cat > "$tmp/short.yaml" <<EOT
steps:
  - name: a
    image: alpine:3.21@sha256:$short
EOT
expect "digest 不足 64 位" 1 "$tmp/short.yaml:3" "$tmp/short.yaml"

cat > "$tmp/nonhex.yaml" <<EOT
steps:
  - name: a
    image: alpine:3.21@sha256:$(printf 'z%.0s' $(seq 1 64))
EOT
expect "非十六進位" 1 "$tmp/nonhex.yaml:3" "$tmp/nonhex.yaml"

expect "檔案不存在" 2 "" "$tmp/none.yaml"

if [ "$fail" -ne 0 ]; then
  echo "SOME FAILED"
  exit 1
fi
echo "ALL PASS"
