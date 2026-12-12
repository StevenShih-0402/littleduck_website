#!/bin/sh
# deploy/backup/db-backup.sh
# Production 資料庫加密備份：pg_dump -> age 加密 -> 本機 backups/ -> rclone 上傳異地 -> 輪替。
# 明文 dump 只存在於管線，不落地；失敗時不輪替、不留暫存檔。
#
# 用法：db-backup.sh <backup.env 路徑>
# 設定：變數見 deploy/backup/backup.env.example；呼叫時環境中已設定的同名變數優先於 env 檔。
# 排程：由 website-deploy 帳號的 crontab 呼叫（SDP-253 搬移前仍在 deploy），stdout／stderr 導到 backups/backup.log（見 docs/db-backup-runbook.md）。
set -eu

AGE_IMAGE=alpine:3.21
RCLONE_IMAGE=rclone/rclone:1.68.2
NAME_RE='^littleduck-db-[0-9]{8}T[0-9]{6}Z\.dump\.age$'

log() { printf '%s %s\n' "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" "$*"; }
die() { log "ERROR: $*" >&2; exit 1; }

env_file=${1:?用法：db-backup.sh <backup.env 路徑>}

# 讀設定：環境變數優先於 env 檔
vars="BACKUP_DB_CONTAINER BACKUP_DIR BACKUP_KEEP_LOCAL BACKUP_KEEP_REMOTE BACKUP_REMOTE BACKUP_RCLONE_CONFIG BACKUP_RECIPIENTS_FILE BACKUP_RCLONE_DOCKER_ARGS"
for v in $vars; do
    if eval "[ \"\${$v+set}\" = set ]"; then
        eval "saved_$v=\$$v; have_$v=1"
    fi
done
[ -r "$env_file" ] || die "讀不到設定檔：$env_file"
# shellcheck disable=SC1090
. "$env_file"
for v in $vars; do
    if eval "[ \"\${have_$v-}\" = 1 ]"; then
        eval "$v=\$saved_$v"
    fi
done

BACKUP_DB_CONTAINER=${BACKUP_DB_CONTAINER:-littleduck-db}
BACKUP_KEEP_LOCAL=${BACKUP_KEEP_LOCAL-3}
BACKUP_KEEP_REMOTE=${BACKUP_KEEP_REMOTE-14}
BACKUP_RCLONE_DOCKER_ARGS=${BACKUP_RCLONE_DOCKER_ARGS:-}

# 容器名稱允許清單：必須在任何 docker 指令之前檢查
if ! printf '%s\n' "$BACKUP_DB_CONTAINER" | grep -Eq '^littleduck-db(-staging|-test[-a-z0-9]*)?$'; then
    die "拒絕備份容器 '$BACKUP_DB_CONTAINER'：只允許 littleduck-db、littleduck-db-staging、littleduck-db-test*"
fi

: "${BACKUP_DIR:?BACKUP_DIR 未設定}"
: "${BACKUP_REMOTE:?BACKUP_REMOTE 未設定}"
: "${BACKUP_RCLONE_CONFIG:?BACKUP_RCLONE_CONFIG 未設定}"
: "${BACKUP_RECIPIENTS_FILE:?BACKUP_RECIPIENTS_FILE 未設定}"

is_pos_int() { case "$1" in ''|*[!0-9]*) return 1 ;; *) [ "$1" -ge 1 ] ;; esac; }
is_pos_int "$BACKUP_KEEP_LOCAL" || die "BACKUP_KEEP_LOCAL 必須是 >= 1 的整數：$BACKUP_KEEP_LOCAL"
is_pos_int "$BACKUP_KEEP_REMOTE" || die "BACKUP_KEEP_REMOTE 必須是 >= 1 的整數：$BACKUP_KEEP_REMOTE"
[ -s "$BACKUP_RECIPIENTS_FILE" ] || die "找不到公鑰檔或內容為空：$BACKUP_RECIPIENTS_FILE"
[ -r "$BACKUP_RCLONE_CONFIG" ] || die "讀不到 rclone 設定：$BACKUP_RCLONE_CONFIG"

umask 077
mkdir -p "$BACKUP_DIR"
chmod 700 "$BACKUP_DIR"

# 防止重疊執行
exec 9>"$BACKUP_DIR/.lock"
flock -n 9 || die "已有另一個備份在執行"

abs() { case "$1" in /*) printf '%s' "$1" ;; *) printf '%s/%s' "$(pwd)" "$1" ;; esac; }
recipients_abs=$(abs "$BACKUP_RECIPIENTS_FILE")
rclone_conf_abs=$(abs "$BACKUP_RCLONE_CONFIG")
dir_abs=$(abs "$BACKUP_DIR")

stamp=$(date -u '+%Y%m%dT%H%M%SZ')
name="littleduck-db-$stamp.dump.age"
partial="$dir_abs/$name.partial"
status_file="$dir_abs/.dump-status.$$"
cleanup() { rm -f "$partial" "$status_file" "$dir_abs/$name.sha256.partial"; }
trap cleanup EXIT
trap 'exit 1' INT TERM

log "開始備份 $BACKUP_DB_CONTAINER -> $name"

# dump 直接管線進加密；用狀態檔取回 pg_dump 的退出碼（POSIX sh 沒有 pipefail）
{
    docker exec "$BACKUP_DB_CONTAINER" sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc' \
        && echo 0 > "$status_file" || echo 1 > "$status_file"
} | docker run --rm -i --memory 128m -v "$recipients_abs:/recipients.txt:ro" "$AGE_IMAGE" \
    sh -c 'apk add --no-cache -q age && age -R /recipients.txt' > "$partial" \
    || die "加密失敗"
[ "$(cat "$status_file" 2>/dev/null || echo 1)" = 0 ] || die "pg_dump 失敗"
[ -s "$partial" ] || die "加密後檔案為空"

chmod 600 "$partial"
mv "$partial" "$dir_abs/$name"
(cd "$dir_abs" && sha256sum "$name" > "$name.sha256.partial" && mv "$name.sha256.partial" "$name.sha256")
chmod 600 "$dir_abs/$name" "$dir_abs/$name.sha256"
log "本機備份完成：$name"

# --- 異地上傳與輪替（任一步失敗即停止，後面的刪除都不做）---
rclone() {
    # shellcheck disable=SC2086
    docker run --rm --memory 128m --user "$(id -u):$(id -g)" -e HOME=/tmp \
        -v "$rclone_conf_abs:/config/rclone/rclone.conf:ro" \
        -v "$dir_abs:/data" $BACKUP_RCLONE_DOCKER_ARGS "$RCLONE_IMAGE" "$@"
}

rclone copy --include "$name" --include "$name.sha256" /data "$BACKUP_REMOTE" \
    || die "上傳異地失敗，不輪替"
remote_list=$(rclone lsf --files-only "$BACKUP_REMOTE") || die "無法列出異地檔案，不輪替"
for f in "$name" "$name.sha256"; do
    printf '%s\n' "$remote_list" | grep -Fxq "$f" || die "異地找不到 $f，不輪替"
done
log "異地上傳並確認完成"

# 列出符合命名的備份檔（由舊到新），印出需要刪除的（超過 keep 份）
stale() { # $1=keep；stdin=檔名清單
    grep -E "$NAME_RE" | sort | awk -v keep="$1" '{a[NR]=$0} END{for(i=1;i<=NR-keep;i++) print a[i]}'
}

for f in $(printf '%s\n' "$remote_list" | stale "$BACKUP_KEEP_REMOTE"); do
    [ "$f" != "$name" ] || continue
    rclone deletefile "$BACKUP_REMOTE/$f" || die "刪除異地舊檔失敗：$f"
    # 校驗檔可能不存在，忽略錯誤
    rclone deletefile "$BACKUP_REMOTE/$f.sha256" >/dev/null 2>&1 || true
    log "異地輪替刪除：$f"
done

for f in $(ls -1 "$dir_abs" | stale "$BACKUP_KEEP_LOCAL"); do
    [ "$f" != "$name" ] || continue
    rm -f "$dir_abs/$f" "$dir_abs/$f.sha256"
    log "本機輪替刪除：$f"
done

log "備份成功：$name"
