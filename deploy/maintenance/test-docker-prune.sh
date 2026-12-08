#!/bin/sh
# deploy/maintenance/test-docker-prune.sh
# docker-prune.sh 的測試：以放在 PATH 最前面的假 docker 記錄呼叫參數，不碰真的 Docker
# （真的 builder prune 會清掉本機 build cache）。
#
# 用法：在 repo 根目錄執行 sh deploy/maintenance/test-docker-prune.sh
# 成功時最後一行為 PASS，失敗時非零退出。
set -eu

here=$(cd "$(dirname "$0")" && pwd)
script="$here/docker-prune.sh"
tmp=$(mktemp -d)
failures=0
trap 'rm -rf "$tmp"' EXIT

mkdir -p "$tmp/bin"
cat > "$tmp/bin/docker" <<'FAKE'
#!/bin/sh
echo "$*" >> "$FAKE_DOCKER_LOG"
case "$1 $2" in
    "system df") echo "TYPE TOTAL"; echo "Build Cache 1 1" ;;
    "builder prune")
        [ "${FAKE_PRUNE_FAIL:-0}" = 1 ] && { echo "boom" >&2; exit 1; }
        echo "Total reclaimed space: 1.5GB" ;;
esac
FAKE
chmod +x "$tmp/bin/docker"
PATH="$tmp/bin:$PATH"
export PATH
FAKE_DOCKER_LOG="$tmp/calls.log"
export FAKE_DOCKER_LOG

ok() { echo "ok   - $1"; }
bad() { echo "FAIL - $1" >&2; failures=$((failures + 1)); }

# run <env 設定...>：執行腳本，輸出在 $tmp/out、$tmp/err，退出碼在 $rc
run() {
    : > "$FAKE_DOCKER_LOG"
    rc=0
    env PRUNE_LOCK_FILE="$tmp/lock" "$@" sh "$script" > "$tmp/out" 2> "$tmp/err" || rc=$?
}
calls_empty() { [ ! -s "$FAKE_DOCKER_LOG" ]; }

# 1. 預設成功
run FAKE_PRUNE_FAIL=0
[ "$rc" = 0 ] && ok "預設成功" || bad "預設成功（rc=$rc）"
prunes=$(grep -c '^builder prune' "$FAKE_DOCKER_LOG" || true)
[ "$prunes" = 1 ] && grep -qx 'builder prune -a -f --filter until=168h' "$FAKE_DOCKER_LOG" \
    && ok "builder prune 參數正確且只呼叫一次" || bad "builder prune 參數"
others=$(grep -vc -e '^builder prune' -e '^system df$' "$FAKE_DOCKER_LOG" || true)
[ "$others" = 0 ] && ok "其餘呼叫只有 system df" || bad "出現其他 docker 呼叫"
tail -n 1 "$tmp/out" | grep -q '清理完成' && ok "最後一行為清理完成" || bad "最後一行"
grep -q 'Total reclaimed space' "$tmp/out" && ok "記錄釋放空間" || bad "釋放空間"
if grep -qvE '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z ' "$tmp/out"; then
    bad "有行缺時間戳"
else ok "每行都有時間戳"; fi

# 2. 禁止的指令
if grep -qE '(volume|image|container|system) prune' "$FAKE_DOCKER_LOG"; then bad "呼叫了禁止的 prune"; else ok "呼叫紀錄沒有禁止的 prune"; fi
if grep -qE '(volume|image|container|system) prune' "$script"; then bad "原始碼含禁止的 prune"; else ok "原始碼沒有禁止的 prune"; fi

# 3. PRUNE_UNTIL
for v in 1h 23h 7d ""; do
    run PRUNE_UNTIL="$v"
    if [ "$rc" != 0 ] && calls_empty && grep -q 'ERROR:' "$tmp/err"; then ok "PRUNE_UNTIL='$v' 被拒絕且未呼叫 docker"; else bad "PRUNE_UNTIL='$v'"; fi
done
run PRUNE_UNTIL=24h
[ "$rc" = 0 ] && grep -qx 'builder prune -a -f --filter until=24h' "$FAKE_DOCKER_LOG" && ok "PRUNE_UNTIL=24h 成功" || bad "PRUNE_UNTIL=24h"

# 4. 清理失敗
run FAKE_PRUNE_FAIL=1
[ "$rc" != 0 ] && grep -q 'ERROR:' "$tmp/err" && ok "清理失敗非零退出並記 ERROR" || bad "清理失敗（rc=$rc）"

# 5. 警告門檻（1 代表幾乎必達；0 不合法）
run PRUNE_DISK_WARN_PCT=1
grep -q 'WARN' "$tmp/out" && ok "門檻 1 時有 WARN" || bad "門檻 1 的 WARN"
run PRUNE_DISK_WARN_PCT=100
[ "$rc" = 0 ] && ! grep -q 'WARN' "$tmp/out" && ok "門檻 100 時沒有 WARN" || bad "門檻 100"
for v in abc 101 0 ""; do
    run PRUNE_DISK_WARN_PCT="$v"
    if [ "$rc" != 0 ] && calls_empty; then ok "PRUNE_DISK_WARN_PCT='$v' 被拒絕且未呼叫 docker"; else bad "PRUNE_DISK_WARN_PCT='$v'"; fi
done

# 6. 鎖被持有
flock "$tmp/lock" sleep 5 &
holder=$!
sleep 1
run FAKE_PRUNE_FAIL=0
if [ "$rc" != 0 ] && ! grep -q '^builder prune' "$FAKE_DOCKER_LOG"; then ok "鎖被持有時不清理並非零退出"; else bad "鎖被持有（rc=$rc）"; fi
kill "$holder" 2>/dev/null || true
wait "$holder" 2>/dev/null || true

if [ "$failures" -gt 0 ]; then
    echo "$failures 個案例失敗" >&2
    exit 1
fi
echo PASS
