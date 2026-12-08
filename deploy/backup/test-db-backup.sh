#!/bin/sh
# deploy/backup/test-db-backup.sh
# db-backup.sh 與 db-restore-drill.sh 的整合測試：用真實 postgres、age、rclone 容器跑完整流程。
# 測試金鑰以 age-keygen 臨時產生，不進版控；異地以 rclone 本機路徑 remote 模擬。
#
# 用法：在 repo 根目錄執行 sh deploy/backup/test-db-backup.sh（需要 Docker 與網路拉映像）
# 成功時最後一行為 PASS，失敗時非零退出。
set -eu

here=$(cd "$(dirname "$0")" && pwd)
backup_sh="$here/db-backup.sh"
drill_sh="$here/db-restore-drill.sh"
suffix=$$
db_name="littleduck-db-test-$suffix"
tmp=$(mktemp -d)
failures=0

cleanup() {
    docker rm -f "$db_name" >/dev/null 2>&1 || true
    rm -rf "$tmp"
}
trap cleanup EXIT

ok() { echo "ok   - $1"; }
bad() { echo "FAIL - $1" >&2; failures=$((failures + 1)); }
check() { # check <描述> <指令...>
    desc=$1; shift
    if "$@"; then ok "$desc"; else bad "$desc"; fi
}
check_not() { # 指令必須失敗
    desc=$1; shift
    if "$@" >/dev/null 2>&1; then bad "$desc"; else ok "$desc"; fi
}
file_exists() { [ -e "$1" ]; }
mode_is() { [ "$(stat -c %a "$1")" = "$2" ]; }

# --- 測試金鑰（臨時產生）---
mkdir -p "$tmp/keys"
docker run --rm alpine:3.21 sh -c 'apk add --no-cache -q age && age-keygen 2>/dev/null' > "$tmp/keys/private.txt"
sed -n 's/^# public key: //p' "$tmp/keys/private.txt" > "$tmp/keys/recipients.txt"
chmod 600 "$tmp/keys/private.txt" "$tmp/keys/recipients.txt"
[ -s "$tmp/keys/recipients.txt" ] || { echo "無法產生測試金鑰" >&2; exit 1; }

# --- 測試資料庫 ---
docker run -d --name "$db_name" -e POSTGRES_USER=tester -e POSTGRES_PASSWORD=pw -e POSTGRES_DB=testdb postgres:16 >/dev/null
i=0; ready=0
while [ "$i" -lt 60 ]; do
    if docker exec "$db_name" psql -U tester -d testdb -Atc 'select 1' >/dev/null 2>&1; then
        sleep 1
        docker exec "$db_name" psql -U tester -d testdb -Atc 'select 1' >/dev/null 2>&1 && { ready=1; break; }
    fi
    i=$((i + 1)); sleep 1
done
[ "$ready" = 1 ] || { echo "測試資料庫未就緒" >&2; exit 1; }
docker exec -i "$db_name" psql -U tester -d testdb -q -v ON_ERROR_STOP=1 <<'SQL'
create table articles (id serial primary key, title text not null);
create table comments (id serial primary key, body text not null);
insert into articles (title) select 'a' || g from generate_series(1, 3) g;
insert into comments (body) select 'c' || g from generate_series(1, 5) g;
SQL


# --- 共用設定 ---
mkdir -p "$tmp/remote"
printf '[sim]\ntype = local\n' > "$tmp/rclone.conf"
chmod 600 "$tmp/rclone.conf"
cat > "$tmp/backup.env" <<ENVEND
BACKUP_DB_CONTAINER=$db_name
BACKUP_DIR=$tmp/backups
BACKUP_KEEP_LOCAL=3
BACKUP_KEEP_REMOTE=14
BACKUP_REMOTE=sim:/remote
BACKUP_RCLONE_CONFIG=$tmp/rclone.conf
BACKUP_RECIPIENTS_FILE=$tmp/keys/recipients.txt
BACKUP_RCLONE_DOCKER_ARGS="-v $tmp/remote:/remote"
ENVEND
run_backup() { sh "$backup_sh" "$tmp/backup.env"; }
count_dump() { ls -1 "$1" | grep -cE '^littleduck-db-[0-9]{8}T[0-9]{6}Z\.dump\.age$' || true; }

# --- 1. 容器名稱允許清單：拒絕 mygo-db，且完全沒有呼叫 docker ---
mkdir -p "$tmp/fakebin"
cat > "$tmp/fakebin/docker" <<STUBEND
#!/bin/sh
echo "\$*" >> "$tmp/docker-calls"
exit 1
STUBEND
chmod +x "$tmp/fakebin/docker"
: > "$tmp/docker-calls"
rc=0
err=$(PATH="$tmp/fakebin:$PATH" BACKUP_DB_CONTAINER=mygo-db sh "$backup_sh" "$tmp/backup.env" 2>&1) || rc=$?
check "拒絕 mygo-db 且非零退出" [ "$rc" -ne 0 ]
case "$err" in *mygo-db*) ok "拒絕訊息點名 mygo-db" ;; *) bad "拒絕訊息點名 mygo-db" ;; esac
check "拒絕時沒有呼叫 docker" [ ! -s "$tmp/docker-calls" ]
for bad_name in littleduck-db-evil littleduck-dbx mygo_v2_db "littleduck-db;x"; do
    rc=0
    PATH="$tmp/fakebin:$PATH" BACKUP_DB_CONTAINER="$bad_name" sh "$backup_sh" "$tmp/backup.env" >/dev/null 2>&1 || rc=$?
    check "拒絕 $bad_name" [ "$rc" -ne 0 ]
done
check "所有拒絕案例都沒有呼叫 docker" [ ! -s "$tmp/docker-calls" ]

# --- 2. 備份成功、權限、沒有明文 ---
check "備份成功" run_backup
dir="$tmp/backups"
check "本機有 1 份密文" [ "$(count_dump "$dir")" = 1 ]
dump=$(ls -1 "$dir" | grep -E '\.dump\.age$' | head -n 1)
check "有校驗檔" file_exists "$dir/$dump.sha256"
check "校驗值正確" sh -c "cd '$dir' && sha256sum -c '$dump.sha256' >/dev/null"
check "備份目錄權限 700" mode_is "$dir" 700
check "密文權限 600" mode_is "$dir/$dump" 600
check "校驗檔權限 600" mode_is "$dir/$dump.sha256" 600
check "目錄內沒有明文 dump" sh -c "! grep -rl PGDMP '$dir'"
check "目錄內只有預期檔案" sh -c "[ \$(ls -A '$dir' | grep -vE '^(littleduck-db-[0-9TZ]+\.dump\.age(\.sha256)?|\.lock)\$' | wc -l) = 0 ]"
check "異地有密文與校驗檔" sh -c "[ -f '$tmp/remote/$dump' ] && [ -f '$tmp/remote/$dump.sha256' ]"
check "異地沒有明文 dump" sh -c "! grep -rl PGDMP '$tmp/remote'"

# --- 3. dump 失敗不留半成品，既有備份不受影響 ---
rc=0
BACKUP_DB_CONTAINER="littleduck-db-test-nonexistent-$suffix" run_backup >/dev/null 2>&1 || rc=$?
check "dump 失敗非零退出" [ "$rc" -ne 0 ]
check "dump 失敗不留 .partial" sh -c "! ls -A '$dir' | grep -q partial"
check "dump 失敗不留狀態檔" sh -c "! ls -A '$dir' | grep -q dump-status"
check "dump 失敗後既有備份仍在" file_exists "$dir/$dump"
check "dump 失敗後沒有多出密文" [ "$(count_dump "$dir")" = 1 ]

# --- 4. 輪替：超過份數只刪最舊，不刪不符命名的檔案 ---
rm -rf "$dir" "$tmp/remote"; mkdir -p "$dir" "$tmp/remote"; chmod 700 "$dir"
for d in 20200101 20200102 20200103 20200104; do
    for base in "$dir" "$tmp/remote"; do
        echo old > "$base/littleduck-db-${d}T000000Z.dump.age"
        echo old > "$base/littleduck-db-${d}T000000Z.dump.age.sha256"
    done
done
for base in "$dir" "$tmp/remote"; do
    echo keep > "$base/notes.txt"
    echo keep > "$base/littleduck-db-bad.dump.age"
done
BACKUP_KEEP_LOCAL=2 BACKUP_KEEP_REMOTE=3 run_backup >/dev/null 2>&1 || bad "輪替案例備份失敗"
check "本機剩 2 份" [ "$(count_dump "$dir")" = 2 ]
check "本機最舊的已刪" sh -c "[ ! -e '$dir/littleduck-db-20200101T000000Z.dump.age' ] && [ ! -e '$dir/littleduck-db-20200101T000000Z.dump.age.sha256' ] && [ ! -e '$dir/littleduck-db-20200103T000000Z.dump.age' ]"
check "本機保留第 4 份舊檔" file_exists "$dir/littleduck-db-20200104T000000Z.dump.age"
check "異地剩 3 份" [ "$(count_dump "$tmp/remote")" = 3 ]
check "異地最舊的已刪" sh -c "[ ! -e '$tmp/remote/littleduck-db-20200101T000000Z.dump.age' ] && [ ! -e '$tmp/remote/littleduck-db-20200102T000000Z.dump.age.sha256' ]"
check "本機與異地都保留最新一份" sh -c "[ \$(ls '$dir'/*.dump.age | grep -v bad | tail -n1 | xargs basename) = \$(ls '$tmp/remote'/*.dump.age | grep -v bad | tail -n1 | xargs basename) ]"
check "不符命名的檔案沒被刪" sh -c "[ -e '$dir/notes.txt' ] && [ -e '$dir/littleduck-db-bad.dump.age' ] && [ -e '$tmp/remote/notes.txt' ] && [ -e '$tmp/remote/littleduck-db-bad.dump.age' ]"

# --- 5. 上傳失敗不輪替 ---
before_remote=$(ls -1 "$tmp/remote" | sort | tr '\n' ' ')
rc=0
BACKUP_REMOTE=nope:/x BACKUP_KEEP_LOCAL=1 BACKUP_KEEP_REMOTE=1 run_backup >/dev/null 2>&1 || rc=$?
check "上傳失敗非零退出" [ "$rc" -ne 0 ]
check "上傳失敗時本機舊檔都在" sh -c "[ -e '$dir/littleduck-db-20200104T000000Z.dump.age' ] && [ \$(ls -1 '$dir' | grep -cE '^littleduck-db-[0-9]{8}T[0-9]{6}Z\.dump\.age\$') -ge 3 ]"
check "上傳失敗時異地沒有變動" [ "$(ls -1 "$tmp/remote" | sort | tr '\n' ' ')" = "$before_remote" ]

# --- 6. 份數設定錯誤 ---
for k in 0 -1 abc ""; do
    rc=0
    BACKUP_KEEP_LOCAL="$k" run_backup >/dev/null 2>&1 || rc=$?
    check "BACKUP_KEEP_LOCAL='$k' 視為設定錯誤" [ "$rc" -ne 0 ]
done
rc=0
BACKUP_KEEP_REMOTE=0 run_backup >/dev/null 2>&1 || rc=$?
check "BACKUP_KEEP_REMOTE=0 視為設定錯誤" [ "$rc" -ne 0 ]

# --- 7. 還原演練 ---
real_docker=$(command -v docker)
cat > "$tmp/fakebin/docker" <<STUBEND2
#!/bin/sh
echo "\$*" >> "$tmp/docker-calls"
exec "$real_docker" "\$@"
STUBEND2
rm -rf "$dir" "$tmp/remote"; mkdir -p "$tmp/remote"
run_backup >/dev/null 2>&1 || bad "演練用備份失敗"
dump=$(ls -1 "$dir" | grep -E '\.dump\.age$' | head -n 1)
drill_leftovers() { docker ps -a --format '{{.Names}}' | grep -cE '^littleduck-restore-drill-' || true; }

: > "$tmp/docker-calls"
rc=0
out=$(PATH="$tmp/fakebin:$PATH" sh "$drill_sh" "$dir/$dump" "$tmp/keys/private.txt" 2>&1) || rc=$?
check "演練成功" [ "$rc" -eq 0 ]
case "$out" in *"articles|3"*) ok "演練筆數 articles=3" ;; *) bad "演練筆數 articles=3" ;; esac
case "$out" in *"comments|5"*) ok "演練筆數 comments=5" ;; *) bad "演練筆數 comments=5" ;; esac
check "演練最後一行為 DRILL OK" [ "$(printf '%s\n' "$out" | tail -n 1)" = "DRILL OK" ]
case "$out" in *private.txt*|*AGE-SECRET-KEY*) bad "輸出沒有私鑰路徑或內容" ;; *) ok "輸出沒有私鑰路徑或內容" ;; esac
check "演練使用 --network none" sh -c "grep -q -- '--network none' '$tmp/docker-calls'"
check "演練後臨時容器已移除" [ "$(drill_leftovers)" = 0 ]

# 校驗值不符：拒絕，且不起容器
mkdir -p "$tmp/tamper"
cp "$dir/$dump" "$dir/$dump.sha256" "$tmp/tamper/"
printf 'x' >> "$tmp/tamper/$dump"
: > "$tmp/docker-calls"
rc=0
PATH="$tmp/fakebin:$PATH" sh "$drill_sh" "$tmp/tamper/$dump" "$tmp/keys/private.txt" >/dev/null 2>&1 || rc=$?
check "校驗值不符時拒絕" [ "$rc" -ne 0 ]
check "校驗值不符時沒有呼叫 docker" [ ! -s "$tmp/docker-calls" ]

# 還原失敗（內容不是有效密文，但校驗值相符）：臨時容器仍被移除
mkdir -p "$tmp/broken"
echo "not an age file" > "$tmp/broken/littleduck-db-20200101T000000Z.dump.age"
(cd "$tmp/broken" && sha256sum littleduck-db-20200101T000000Z.dump.age > littleduck-db-20200101T000000Z.dump.age.sha256)
: > "$tmp/docker-calls"
rc=0
PATH="$tmp/fakebin:$PATH" sh "$drill_sh" "$tmp/broken/littleduck-db-20200101T000000Z.dump.age" "$tmp/keys/private.txt" >/dev/null 2>&1 || rc=$?
check "還原失敗非零退出" [ "$rc" -ne 0 ]
check "還原失敗時確實起過臨時容器" sh -c "grep -q 'run -d --name littleduck-restore-drill-' '$tmp/docker-calls'"
check "還原失敗後臨時容器已移除" [ "$(drill_leftovers)" = 0 ]

# 筆數查詢只有 SELECT
sql=$(sh "$drill_sh" --print-count-sql)
case "$sql" in SELECT*) ok "--print-count-sql 以 SELECT 開頭" ;; *) bad "--print-count-sql 以 SELECT 開頭" ;; esac
if printf '%s' "$sql" | grep -qiE 'insert|update|delete|drop|create|alter|truncate'; then bad "--print-count-sql 沒有寫入語句"; else ok "--print-count-sql 沒有寫入語句"; fi
prod_counts=$(docker exec "$db_name" psql -U tester -d testdb -At -c "$sql" | tr '\n' ' ')
check "--print-count-sql 在資料庫上查得到同款筆數" [ "$prod_counts" = "articles|3 comments|5 " ]

if [ "$failures" -ne 0 ]; then
    echo "$failures 個案例失敗" >&2
    exit 1
fi
echo PASS
