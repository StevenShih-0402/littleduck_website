#!/bin/sh
# deploy/backup/db-restore-drill.sh
# 還原演練：驗證 .sha256 -> 解密 -> 還原到臨時 postgres:16（無網路、不掛 volume）-> 輸出各資料表筆數。
# 在持有 age 私鑰的維運者本機執行；不連線也不寫入 Production。成功或失敗都會移除臨時容器。
#
# 用法：
#   db-restore-drill.sh <加密備份檔> <age 私鑰檔>   （同目錄需有 <加密備份檔>.sha256）
#   db-restore-drill.sh --print-count-sql             只印出演練使用的唯讀筆數查詢（只有 SELECT）
# 成功時最後一行為 DRILL OK。私鑰路徑與內容不會出現在輸出中。
set -eu

AGE_IMAGE=alpine:3.21
PG_IMAGE=postgres:16

# 演練與 Production 查詢共用同一段 SQL，避免兩邊算法不同
COUNT_SQL="SELECT table_name, (xpath('/row/c/text()', query_to_xml(format('SELECT count(*) AS c FROM %I.%I', table_schema, table_name), false, true, '')))[1]::text::bigint AS row_count FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY table_name;"

if [ "${1:-}" = "--print-count-sql" ]; then
    printf '%s\n' "$COUNT_SQL"
    exit 0
fi

backup=${1:?用法：db-restore-drill.sh <加密備份檔> <age 私鑰檔>}
keyfile=${2:?用法：db-restore-drill.sh <加密備份檔> <age 私鑰檔>}

die() { echo "ERROR: $*" >&2; exit 1; }

[ -f "$backup" ] || die "找不到備份檔"
[ -f "$backup.sha256" ] || die "找不到校驗檔 $(basename "$backup").sha256"
[ -r "$keyfile" ] || die "讀不到私鑰檔"

abs() { case "$1" in /*) printf '%s' "$1" ;; *) printf '%s/%s' "$(pwd)" "$1" ;; esac; }
backup_abs=$(abs "$backup")
key_abs=$(abs "$keyfile")

# 先比對校驗值，不符就停止，不碰 docker
(cd "$(dirname "$backup_abs")" && sha256sum -c "$(basename "$backup_abs").sha256" >/dev/null 2>&1) \
    || die "SHA-256 校驗值不符，停止演練"
echo "校驗值相符"

umask 077
name="littleduck-restore-drill-$(date -u '+%Y%m%dT%H%M%SZ')-$$"
status_file=$(mktemp)
cleanup() {
    docker rm -f -v "$name" >/dev/null 2>&1 || true
    rm -f "$status_file"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

docker run -d --name "$name" --network none --memory 256m \
    -e POSTGRES_PASSWORD=drill -e POSTGRES_DB=drill "$PG_IMAGE" >/dev/null

i=0; ready=0
while [ "$i" -lt 60 ]; do
    if docker exec "$name" psql -U postgres -d drill -Atc 'select 1' >/dev/null 2>&1; then
        sleep 1
        if docker exec "$name" psql -U postgres -d drill -Atc 'select 1' >/dev/null 2>&1; then ready=1; break; fi
    fi
    i=$((i + 1)); sleep 1
done
[ "$ready" = 1 ] || die "臨時資料庫未就緒"

echo "解密並還原中"
{
    docker run --rm -i --memory 128m -v "$key_abs:/key.txt:ro" "$AGE_IMAGE" \
        sh -c 'apk add --no-cache -q age && age -d -i /key.txt' < "$backup_abs" \
        && echo 0 > "$status_file" || echo 1 > "$status_file"
} | docker exec -i "$name" pg_restore --exit-on-error --no-owner -U postgres -d drill \
    || die "還原失敗"
[ "$(cat "$status_file")" = 0 ] || die "解密失敗"

echo "各資料表筆數（table|count）："
docker exec "$name" psql -U postgres -d drill -At -c "$COUNT_SQL"
echo "DRILL OK"
