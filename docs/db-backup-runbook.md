# 資料庫備份與還原 runbook

Production 資料庫（容器 `littleduck-db`）的每日加密備份、還原與還原演練（SDP-212）。部署與回滾見 [deployment-runbook.md](deployment-runbook.md)。

## 1. 備份機制

```mermaid
flowchart LR
    Cron(["crontab 每日 04:00（台灣時間）"]) --> Dump("docker exec pg_dump -Fc")
    Dump -- "管線，明文不落地" --> Age("age 公鑰加密")
    Age --> Local[("主機 backups/")]
    Local --> R2[("Cloudflare R2")]
    R2 --> Rotate("輪替：本機 3 份、R2 14 份")
```

- 腳本：`/opt/littleduck-api/db-backup.sh`（由 CD 部署包帶上主機，原始檔在 `deploy/backup/db-backup.sh`）。
- 只接受容器名稱 `littleduck-db`、`littleduck-db-staging`、`littleduck-db-test*`，其他名稱（例如 mygo_v2_anon 的容器）在任何 docker 指令之前就拒絕。
- 工具都以用完即刪的容器執行（`alpine:3.21` 裝 `age`、`rclone/rclone:1.68.2`，各限 128 MB 記憶體），主機不安裝任何套件。
- 檔名：`littleduck-db-<YYYYmmddTHHMMSSZ>.dump.age`（UTC 時間戳）與校驗檔 `<同名>.sha256`。輪替只處理符合這個樣式的檔案。
- 順序：dump 加密 → 校驗檔 → 上傳並以 `rclone lsf` 確認 → 異地輪替 → 本機輪替。任一步失敗就停止，不做任何刪除。
- 記錄檔：`/opt/littleduck-api/backups/backup.log`。

## 2. 主機初次設定

以下動作的 R2 與金鑰部分由維運者在自己的機器完成，主機只放公鑰。

### 2.1 R2 bucket 與 API token

- 建立 bucket，**不開公開存取，也不開 `r2.dev` 子網域與自訂網域**。
- 建立 API token，權限選 Object Read & Write，**範圍只限這個 bucket**。

### 2.2 產生 age 金鑰對

在本機（不是主機）執行：

```bash
docker run --rm alpine:3.21 sh -c 'apk add --no-cache -q age && age-keygen' > age-private.txt
sed -n 's/^# public key: //p' age-private.txt > recipients.txt   # 只有公鑰
chmod 600 age-private.txt recipients.txt
```

- **私鑰 `age-private.txt` 離線保存至少兩處**，不上主機、不進版控。私鑰遺失代表所有備份無法解密。
- `recipients.txt` 只有一行 `age1…` 公鑰。

### 2.3 放置設定檔

在主機 `/opt/littleduck-api/backup/`（權限 700）放三個檔案（權限 600）：

| 檔案 | 內容 |
|------|------|
| `backup.env` | 依 `deploy/backup/backup.env.example` 填寫：`BACKUP_KEEP_LOCAL=3`、`BACKUP_KEEP_REMOTE=14`、`BACKUP_REMOTE=r2:<bucket>/littleduck-db`、`BACKUP_RCLONE_CONFIG`、`BACKUP_RECIPIENTS_FILE` |
| `rclone.conf` | R2 remote（範例在 `backup.env.example` 底部，必須含 `no_check_bucket = true`） |
| `recipients.txt` | 只有公鑰 |

另外建立備份與記錄檔的目錄，讓第 3 節 crontab 的 `>> /opt/littleduck-api/backups/backup.log` 在第一次排程執行前就有目錄可寫（重導向在腳本啟動前執行，目錄不存在會直接失敗）：

```bash
ssh website-deploy@<主機> 'mkdir -p -m 700 /opt/littleduck-api/backups'
```

這些檔案不放進 api 的 `.env`，CD 的 scp 也不會覆寫它們。放好後確認主機上沒有私鑰：`! grep -rl AGE-SECRET-KEY /opt/littleduck-api/backup`。

## 3. 排程

`website-deploy` 帳號的 crontab（SDP-253 搬移前仍在 `deploy` 帳號底下） 每天台灣時間 04:00 執行。cron 依主機時區解讀，不使用 `CRON_TZ`：

| 主機時區 | crontab 時間欄 |
|----------|----------------|
| UTC（`date +%z` 為 `+0000`） | `0 20 * * *`（前一日 UTC 20:00 = 台灣 04:00） |
| 其他 | 依 `date +%z` 把台灣 04:00（UTC+8）換算成主機本地時間 |

安裝（UTC 主機）：

```bash
ssh website-deploy@<主機>
(crontab -l 2>/dev/null; echo '0 20 * * * sh /opt/littleduck-api/db-backup.sh /opt/littleduck-api/backup/backup.env >> /opt/littleduck-api/backups/backup.log 2>&1') | crontab -
crontab -l
```

移除（停止備份）：`crontab -e` 刪掉該行。腳本與設定留在主機上無害。

## 4. 手動備份

```bash
ssh website-deploy@<主機>
sh /opt/littleduck-api/db-backup.sh /opt/littleduck-api/backup/backup.env
ls -l /opt/littleduck-api/backups
```

用法：`db-backup.sh <backup.env 路徑>`。呼叫時環境中已設定的同名變數優先於 env 檔。

## 5. 每週檢查

- `tail -n 20 /opt/littleduck-api/backups/backup.log`：最後一筆應為「備份成功」，時間在 24 小時內。
- `ls -l /opt/littleduck-api/backups`：有最近 3 天的 `*.dump.age` 與 `.sha256`，權限 600。
- 異地：本機有 `rclone.conf` 的機器上執行 `docker run --rm -v <rclone.conf>:/config/rclone/rclone.conf:ro rclone/rclone:1.68.2 lsf <BACKUP_REMOTE>`，最新檔案日期為近 24 小時。

目前沒有主動告警，只能靠這份檢查發現備份中斷。

## 6. 從異地取回並還原到 Production

私鑰留在你的本機，密文以管線串流送到主機，解密後的內容不落地。

1. **取回密文與校驗檔**（本機，需要有讀取權限的 `rclone.conf`）：

   ```bash
   mkdir -p restore
   docker run --rm -v <rclone.conf 路徑>:/config/rclone/rclone.conf:ro -v "$PWD/restore":/data \
       rclone/rclone:1.68.2 copy --include '<備份檔名>*' <BACKUP_REMOTE> /data
   (cd restore && sha256sum -c <備份檔名>.sha256)
   ```

2. **停 api**（避免還原期間有新寫入）：

   ```bash
   ssh website-deploy@<主機> 'docker stop littleduck-api'
   ```

3. **解密並還原**（`--clean --if-exists` 會先刪除既有物件，**會覆蓋 Production 現有資料**；操作前確認要還原的時間點）：

   ```bash
   docker run --rm -i -v <私鑰檔路徑>:/key.txt:ro alpine:3.21 \
       sh -c 'apk add --no-cache -q age && age -d -i /key.txt' < restore/<備份檔名> \
     | ssh website-deploy@<主機> 'docker exec -i littleduck-db sh -c "pg_restore --clean --if-exists --no-owner --single-transaction --exit-on-error -U \"\$POSTGRES_USER\" -d \"\$POSTGRES_DB\""'
   ```

4. **啟動 api 並做健康檢查**：

   ```bash
   ssh website-deploy@<主機> 'docker start littleduck-api'
   curl -fsS https://api.stevenshih-littleduck.com/health
   ```

`--single-transaction` 讓整個還原在同一個交易內執行：任何一步失敗都會整批回滾，Production 維持還原前的狀態，不會留下已被 DROP 的資料表。還原失敗時 api 保持停止，先排除原因（容器內 `pg_restore` 的錯誤訊息會顯示在本機終端）。

## 7. 還原演練

目的：證明備份可解密、可還原。在持有私鑰的本機執行，不連線 Production。

1. 依第 6 節第 1 步取回最近一份密文與校驗檔到 `drill/`。
2. 在 repo 根目錄執行：

   ```bash
   sh deploy/backup/db-restore-drill.sh drill/<備份檔名> <私鑰檔路徑>
   ```

   用法：`db-restore-drill.sh <加密備份檔> <age 私鑰檔>`。腳本會比對 `.sha256`（不符就停止）、起臨時容器 `littleduck-restore-drill-<時間戳>-<pid>`（`postgres:16`、`--network none`、`--memory 256m`、不掛 volume）、解密並 `pg_restore --exit-on-error --no-owner`，輸出各資料表筆數，最後一行為 `DRILL OK`。成功或失敗都會移除臨時容器。
3. 取 Production 筆數，與步驟 2 的輸出逐表比對。筆數查詢用同一段唯讀 SQL：

   ```bash
   sh deploy/backup/db-restore-drill.sh --print-count-sql | ssh website-deploy@<主機> 'docker exec -i littleduck-db sh -c "psql -U \"\$POSTGRES_USER\" -d \"\$POSTGRES_DB\" -At"'
   ```

   備份之後才新增的資料會造成少量差異，要在紀錄中註明。
4. 在下表追加一列。

### 演練紀錄

| 日期 | 備份檔 | 資料表筆數比對 | 結果 |
|------|--------|----------------|------|
|      |        |                |      |

## 8. 疑難排解

| 現象 | 處理 |
|------|------|
| `crontab` 回報 not allowed | `website-deploy` 被 `/etc/cron.deny` 擋下；需要改用其他排程方式，先回報 |
| rclone 報無權建立 bucket | `rclone.conf` 缺 `no_check_bucket = true` |
| `已有另一個備份在執行` | 上一次備份尚未結束；若確定沒有程序在跑，檢查 `backups/.lock` 是否被其他程序持有 |
| 校驗值不符 | 檔案下載不完整或被改動，重新取回；仍不符改用前一份 |
