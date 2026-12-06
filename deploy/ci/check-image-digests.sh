#!/bin/sh
# 檢查映像是否都以 digest 釘選（name:tag@sha256:<64 位十六進位>）。
# 用法：sh deploy/ci/check-image-digests.sh [檔案…]
#   不帶參數時檢查預設清單（CI 與 compose 檔、Dockerfile）。
# 規則：
#   - YAML 的 `image:` 值必須帶 @sha256:；`image: ${…}`（變數引用，自家映像）放行。
#   - Dockerfile 的 `FROM` 必須帶 @sha256:；`FROM scratch` 與引用前一階段名稱放行。
# 有任何一個未釘選就列出「檔案:行號: 映像」並 exit 1。
set -eu

if [ "$#" -eq 0 ]; then
  set -- .woodpecker/*.yaml backend/Dockerfile frontend/Dockerfile \
    backend/docker-compose*.yml deploy/web/docker-compose*.yml \
    deploy/woodpecker/docker-compose.yml
fi

total=0
bad=0
for f in "$@"; do
  if [ ! -f "$f" ]; then
    echo "找不到檔案: $f" >&2
    exit 2
  fi
  case "$(basename "$f")" in
    Dockerfile*) mode=docker ;;
    *) mode=yaml ;;
  esac
  out=$(awk -v file="$f" -v mode="$mode" '
    function pinned(ref,   i, rest) {
      i = index(ref, "@sha256:")
      if (i == 0) return 0
      rest = substr(ref, i + 8)
      if (length(rest) != 64) return 0
      return (rest ~ /^[0-9a-f]+$/)
    }
    function report(ref) {
      total++
      if (!pinned(ref)) { printf "%s:%d: %s\n", file, NR, ref; bad++ }
    }
    {
      line = $0
      sub(/\r$/, "", line)
    }
    mode == "yaml" {
      if (line ~ /^[ \t]*#/) next
      if (line !~ /^[ \t]*(-[ \t]+)?image:[ \t]*/) next
      sub(/^[ \t]*(-[ \t]+)?image:[ \t]*/, "", line)
      sub(/[ \t]+#.*$/, "", line)
      gsub(/["\047]/, "", line)
      sub(/[ \t]+$/, "", line)
      if (line == "" || line ~ /^\$\{/) next
      report(line)
      next
    }
    mode == "docker" {
      if (toupper(substr(line, 1, 5)) != "FROM ") next
      n = split(line, w, /[ \t]+/)
      i = 2
      while (i <= n && w[i] ~ /^--/) i++
      ref = w[i]
      if (ref == "") next
      lref = tolower(ref)
      if (lref != "scratch" && !(lref in stages)) report(ref)
      if (i + 2 <= n && toupper(w[i + 1]) == "AS") stages[tolower(w[i + 2])] = 1
    }
    END { printf "TOTAL %d %d\n", total, bad }
  ' "$f")
  # 最後一行是統計，其餘是未釘選清單
  stat=$(printf '%s\n' "$out" | tail -n 1)
  list=$(printf '%s\n' "$out" | sed '$d')
  [ -n "$list" ] && printf '%s\n' "$list"
  t=$(echo "$stat" | cut -d' ' -f2)
  b=$(echo "$stat" | cut -d' ' -f3)
  total=$((total + t))
  bad=$((bad + b))
done

if [ "$bad" -gt 0 ]; then
  echo "FAIL: $bad 個映像未釘選 digest（共檢查 $total 個）" >&2
  exit 1
fi
echo "OK: $total 個映像皆已釘選 digest"
