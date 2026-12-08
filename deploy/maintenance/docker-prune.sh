#!/bin/sh
# deploy/maintenance/docker-prune.sh
# 每週清理主機的 Docker build cache：只清超過 PRUNE_UNTIL 的 cache，不動映像、容器、volume。
#
# 用法：docker-prune.sh（不帶參數；設定只用環境變數）
#   PRUNE_UNTIL          保留時間，格式 <小時數>h，須 >= 24h（預設 168h）
#   PRUNE_DISK_WARN_PCT  根磁碟用量警告門檻，1-100 的整數（預設 85）
#   PRUNE_LOCK_FILE      flock 鎖檔（預設 /tmp/littleduck-docker-prune.lock）
# 排程（主機為 UTC，台灣時間每週日 05:00，避開 04:00 的資料庫備份）：
#   0 21 * * 6 sh /opt/littleduck-api/docker-prune.sh >> /opt/littleduck-api/maintenance/docker-prune.log 2>&1
# 每行輸出以 UTC 時間戳開頭；錯誤以 ERROR: 寫 stderr 並非零退出。見 docs/disk-maintenance-runbook.md。
set -eu

PRUNE_UNTIL=${PRUNE_UNTIL-168h}
PRUNE_DISK_WARN_PCT=${PRUNE_DISK_WARN_PCT-85}
PRUNE_LOCK_FILE=${PRUNE_LOCK_FILE-/tmp/littleduck-docker-prune.lock}

ts() { date -u +%Y-%m-%dT%H:%M:%SZ; }
log() { printf '%s %s\n' "$(ts)" "$*"; }
logn() { while IFS= read -r line; do log "$line"; done; }
fail() { printf '%s ERROR: %s\n' "$(ts)" "$*" >&2; exit 1; }

# --- 設定檢查（在任何 docker 指令之前）---
case "$PRUNE_UNTIL" in
    ''|*[!0-9h]*|h*|*h?*) fail "PRUNE_UNTIL 格式不合法：'$PRUNE_UNTIL'（須為 <小時數>h）" ;;
    *h) ;;
    *) fail "PRUNE_UNTIL 格式不合法：'$PRUNE_UNTIL'（須為 <小時數>h）" ;;
esac
hours=${PRUNE_UNTIL%h}
[ "$hours" -ge 24 ] 2>/dev/null || fail "PRUNE_UNTIL 不得小於 24h：'$PRUNE_UNTIL'"
case "$PRUNE_DISK_WARN_PCT" in
    ''|*[!0-9]*) fail "PRUNE_DISK_WARN_PCT 須為 1-100 的整數：'$PRUNE_DISK_WARN_PCT'" ;;
esac
{ [ "$PRUNE_DISK_WARN_PCT" -ge 1 ] && [ "$PRUNE_DISK_WARN_PCT" -le 100 ]; } 2>/dev/null \
    || fail "PRUNE_DISK_WARN_PCT 須為 1-100 的整數：'$PRUNE_DISK_WARN_PCT'"

# --- 取得鎖 ---
exec 9>"$PRUNE_LOCK_FILE" || fail "無法開啟鎖檔：$PRUNE_LOCK_FILE"
flock -n 9 || fail "已有另一個清理在執行（鎖檔 $PRUNE_LOCK_FILE）"

root_pct() { df -P / | awk 'NR==2 { gsub("%", "", $5); print $5 }'; }

snapshot() { # snapshot <前|後>
    log "清理$1 df -P /"
    df -P / | logn
    log "清理$1 docker system df"
    docker system df 2>&1 | logn
}

log "開始清理 build cache（until=$PRUNE_UNTIL）"
snapshot 前

if out=$(docker builder prune -a -f --filter "until=$PRUNE_UNTIL" 2>&1); then
    reclaimed=$(printf '%s\n' "$out" | grep 'Total reclaimed space' || true)
    log "${reclaimed:-Total reclaimed space: （未回報）}"
else
    printf '%s\n' "$out" | while IFS= read -r line; do printf '%s %s\n' "$(ts)" "$line" >&2; done
    fail "docker builder prune 失敗"
fi

snapshot 後

pct=$(root_pct)
if [ "$pct" -ge "$PRUNE_DISK_WARN_PCT" ]; then
    log "WARN: 根磁碟用量 ${pct}% 已達門檻 ${PRUNE_DISK_WARN_PCT}%，請依 docs/disk-maintenance-runbook.md 處理"
fi
log "清理完成"
