# Design：Production 資料庫備份排程與還原演練（SDP-212）

## Context

動機見 proposal.md「Why」，行為契約見 `specs/db-backup/spec.md`。

現況與限制（皆以程式碼與 runbook 為準）：

- Production 資料庫是 `backend/docker-compose.prod.yml` 的 `db` 服務，容器 `littleduck-db`、映像 `postgres:16`、資料在 named volume `pgdata`，只在 project 的 default 網路，沒有對主機開埠。帳號、密碼、資料庫名稱由 `/opt/littleduck-api/.env` 的 `DB_USER`、`DB_PASSWORD`、`DB_NAME` 帶入容器的 `POSTGRES_*`。
- 主機是與 mygo_v2_anon 共用的 Hetzner CX23（4 GB，`docs/deployment-runbook.md` 第 3 節：Production 全部用到上限時 `available` 約剩 1067M）。部署帳號 `deploy` **只能操作 docker、沒有 sudo**，不能用 apt 安裝套件。
- CD（`.woodpecker/cd-backend-production.yaml`）把 `deploy/ci/backend-bundle.sh` 組出的 `bundle/` 以 scp 上傳到 `/opt/littleduck-api/`，不會刪除目錄內其他檔案。
- 維運網關 `ops/host-ops.toml` 的 `api-production` 對應 `/opt/littleduck-api`、容器 `littleduck-api`、`littleduck-db`。
- 本專案沒有 shell 腳本的 CI 步驟；既有腳本測試（`deploy/ci/test-verify-commit-status.sh`、`deploy/edge/test-install-sites.sh`）是本機以 `sh` 執行、需要 Docker。

## Goals / Non-Goals

**Goals:**

- 每天自動產生一份 Production 資料庫的加密備份，本機與異地各保留固定份數。
- 備份流程完全不碰 mygo_v2_anon 的資源，也不需要 sudo 或在主機安裝套件。
- 能證明備份可還原：有一支演練工具與一份 runbook，並實際演練一次。

**Non-Goals:**

- Staging 資料庫的排程備份（腳本支援 `littleduck-db-staging`，但本次不安裝排程）。
- 時間點還原（PITR／WAL 封存）。
- 備份失敗的主動告警（Email、Slack 等）；本次只寫記錄檔，告警另開 issue。
- 把腳本測試加進 Woodpecker CI（要掛 docker.sock，另評估）。
- 修改 `ops/host-ops.toml`（不在本次寫入範圍，見「部署備註」）。

## Decisions

### D1 排程放在主機 `deploy` 帳號的 crontab，而不是 compose sidecar

- **選擇**：`deploy` 帳號的使用者 crontab 每天呼叫 `/opt/littleduck-api/db-backup.sh`。
- **理由**：sidecar 容器需要同時有 pg_dump、加密工具與 rclone，得自建映像並納入 CI 的建置與 Trivy 掃描，還要常駐佔記憶體；crontab 不需要 sudo，而且備份時才短暫起容器。
- **替代方案**：
  - compose 加 `db-backup` 服務（上述理由不採用）；
  - systemd timer（使用者 timer 需要 `loginctl enable-linger`，要 sudo，不採用）。
- **前提**：`deploy` 能使用 `crontab`（沒有被 `/etc/cron.deny` 擋下）。合併後第一個維運任務先確認；不能用時停下回報，改用 sidecar 需修訂提案。

### D2 dump 在資料庫容器內執行，工具全部以容器提供

- `docker exec littleduck-db sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc'`：用容器內與伺服器同版的 pg_dump，帳密取自容器自己的環境變數，腳本**不讀 `.env`**。
- 加密工具與 rclone 以 `docker run --rm -i` 執行，映像釘固定版本 tag，主機不安裝任何套件。
- dump 以管線直接送進加密工具，再寫到暫存檔 `*.partial`，成功後 `mv` 成正式檔名；**明文 dump 不落地**。
- 全程 `umask 077`，並以 `flock` 防止重疊執行。
- **容器名稱防護**：`BACKUP_DB_CONTAINER` 必須符合 `^littleduck-db(-staging|-test[-a-z0-9]*)?$`，在任何 docker 指令之前檢查。

### D3 加密：age 非對稱加密（user 已確認 Q2）

- 用 `age` 以**公鑰**（recipient）加密：`age -R <recipients 檔>`。主機只放公鑰檔 `recipients.txt`，**私鑰不上主機**，由 user 離線保存至少兩處。主機或 R2 被入侵時都無法解密；代價是還原與演練都要在持有私鑰的機器上做（D7）。
- age 沒有官方容器映像，執行方式固定為 `docker run --rm -i alpine:3.21 sh -c 'apk add --no-cache -q age && age …'`（映像釘 `alpine:3.21`，套件來自該版 Alpine 的官方套件庫）。主機上傳 R2 本來就要對外連線，每次安裝套件可以接受。
- 測試用 `age-keygen` 臨時產生金鑰對，不寫進版控。
- 不採用的方案：GnuPG（效果相同，但金鑰環管理較繁瑣）；`rclone crypt`、`openssl enc` 等對稱加密（密語要放在主機上）。

### D4 異地儲存：Cloudflare R2，用 rclone 上傳（user 已確認 Q1）

- 用 `rclone/rclone` 容器上傳（映像釘固定版本 tag）。rclone 的 S3 設定用 `provider = Cloudflare`，endpoint 填 `https://<account id>.r2.cloudflarestorage.com`。若 API token 只開單一 bucket 的權限，要設 `no_check_bucket = true`，否則 rclone 會因為無權建立 bucket 而失敗。
- 設定放在 `/opt/littleduck-api/backup/rclone.conf`（600），以唯讀掛載進 rclone 容器；腳本只引用 remote 名稱與路徑（`BACKUP_REMOTE`，例：`r2:<bucket>/littleduck-db`）。
- 每份備份上傳加密檔與 `.sha256` 兩個檔案；上傳後以 `rclone lsf` 確認兩個檔案都在 R2，才算成功。
- R2 bucket 與 API token 由 user 自行建立（ldops 的 cloudflare 目標只管 DNS）：
  - bucket 不開公開存取，也不開 `r2.dev` 子網域與自訂網域；
  - token 權限選「Object Read & Write」，範圍只限這個 bucket。

### D5 保留與輪替（user 已確認 Q3）

- Production 設定為本機保留 **3** 份（`BACKUP_KEEP_LOCAL=3`）、R2 保留 **14** 份（`BACKUP_KEEP_REMOTE=14`）。每日一份，等於本機 3 天、異地 14 天。
- 檔名：`littleduck-db-<YYYYmmddTHHMMSSZ>.dump.age`，外加同名 `.sha256`。輪替只比對這個樣式，依檔名排序刪除最舊的。
- 順序固定為：dump＋加密 → 寫校驗檔 → 上傳並確認 → 異地輪替 → 本機輪替。任一步失敗就停止，後面的刪除都不做。
- `BACKUP_KEEP_LOCAL`、`BACKUP_KEEP_REMOTE` 小於 1 時視為設定錯誤，直接失敗。
- **排程時間**：每日台灣時間 04:00（UTC+8，無日光節約）。crontab 依主機時區解讀：
  - 主機為 UTC 時寫 `0 20 * * *`（前一日 UTC 20:00）；
  - 主機時區不是 UTC 時，依 `date +%z` 換算。
  - 不依賴 `CRON_TZ`，因為 Debian／Ubuntu 的 cron 不一定支援。

### D6 設定檔與路徑

| 項目 | 位置 | 誰放 | 權限 |
|------|------|------|------|
| 備份腳本 | `/opt/littleduck-api/db-backup.sh` | CD（部署包） | 預設 |
| 備份設定 | `/opt/littleduck-api/backup/backup.env` | 維運（依 `deploy/backup/backup.env.example`） | 600 |
| rclone 設定 | `/opt/littleduck-api/backup/rclone.conf` | 維運 | 600 |
| 加密公鑰 | `/opt/littleduck-api/backup/recipients.txt` | 維運 | 600 |
| 備份檔與記錄檔 | `/opt/littleduck-api/backups/` | 腳本自動建立 | 700／600 |

- `backup.env` 的變數（名稱以 `backup.env.example` 為準，只寫名稱，不寫值）：`BACKUP_DB_CONTAINER`、`BACKUP_DIR`、`BACKUP_KEEP_LOCAL`、`BACKUP_KEEP_REMOTE`、`BACKUP_REMOTE`、`BACKUP_RCLONE_CONFIG`、`BACKUP_RECIPIENTS_FILE`。
- 用法：`db-backup.sh <backup.env 路徑>`，stdout／stderr 由 crontab 導到 `backups/backup.log`。呼叫時環境中已設定的同名變數優先於 `backup.env`（測試與執行驗證靠這點覆寫）；`BACKUP_DB_CONTAINER` 未設定時預設 `littleduck-db`。
- 還原演練腳本 `db-restore-drill.sh <加密備份> <私鑰檔>` 不進部署包，只在 user 本機執行（D7）。

### D7 還原演練：在 user 本機做（user 已確認 Q4）

- 演練在 user 本機（WSL＋Docker）執行，私鑰不上主機。流程如下：
  1. 用 rclone 容器從 R2 取回密文與 `.sha256`，需要 user 本機另有一份 R2 讀取用的 `rclone.conf`；
  2. 在 repo 根目錄執行 `sh deploy/backup/db-restore-drill.sh <密文> <私鑰檔>`；
  3. 把演練結果與 Production 的筆數比對。Production 筆數以唯讀查詢 `littleduck-db` 取得，由 host-ops 觀察或 user 手動查。
- 查詢筆數的 SQL 由 `db-restore-drill.sh --print-count-sql` 印出，演練與 Production 用同一段，避免兩邊算法不同。這段 SQL 只有 SELECT。
- 解密同樣用 `alpine:3.21` 容器裝 `age`（D3）。私鑰以唯讀掛載進容器，路徑與內容都不得出現在輸出中。
- 先比對 `.sha256`，不符就停止。
- 起臨時容器 `littleduck-restore-drill-<時間戳>`（`postgres:16`、`--network none`、`--memory 256m`，不掛 volume），解密後以管線送進容器內的 `pg_restore --exit-on-error --no-owner`。
- 還原後輸出每個資料表的精確筆數（`count(*)`），最後一行印 `DRILL OK`。
- `trap` 保證成功或失敗都 `docker rm -f` 臨時容器。
- 演練紀錄（日期、備份檔名、資料表筆數、與當時 Production 筆數的比對、結果）由人工追加到 runbook。

### D8 測試

`deploy/backup/test-db-backup.sh` 以真實工具在本機跑完整流程，不 mock 被測腳本：

- 起 `littleduck-db-test-<隨機>` 容器並灌入測試資料；
- 用測試專用的加密金鑰，以 rclone 的本機路徑 remote 模擬異地；
- 案例：
  - 備份成功、檔案權限 600／700、目錄內沒有明文 dump；
  - 超過份數時本機與「異地」都只刪最舊的，且不刪不符命名的檔案；
  - 上傳失敗時不刪任何檔案；
  - 拒絕 `mygo-db` 等不在允許清單的名稱，且沒有呼叫 docker；
  - 演練還原後筆數與灌入的資料一致，並且臨時容器已移除；
  - 校驗值不符時拒絕還原。
- 結束時清掉所有測試容器與暫存目錄，最後一行印 `PASS`。

## 資料流

```mermaid
flowchart LR
    %% 宣告區
    Cron(["crontab 每日觸發"])
    Guard{"容器名稱在允許清單？"}
    Reject(["拒絕，非零退出"])
    Dump("pg_dump -Fc")
    Encrypt("加密")
    LocalStore[("本機 backups/")]
    Upload("rclone 上傳")
    Verified{"異地確認存在？"}
    Offsite[("異地儲存")]
    Fail(["失敗，不輪替"])
    Rotate("異地與本機輪替")
    Done(["記錄成功"])

    subgraph HostBox["Production 主機"]
        Guard
        Dump
        Encrypt
        LocalStore
        Upload
        Verified
        Rotate
    end

    %% 連線區
    Cron ==> Guard
    Guard -- "否" --> Reject
    Guard == "是" ==> Dump
    Dump == "管線，明文不落地" ==> Encrypt
    Encrypt ==> LocalStore
    LocalStore ==> Upload
    Upload -.-> Offsite
    Upload ==> Verified
    Verified -- "否" --> Fail
    Verified == "是" ==> Rotate
    Rotate ==> Done
```

- dump 在 `littleduck-db` 容器內執行；加密與 rclone 都是用完即刪的容器。
- 任一步失敗都走「失敗，不輪替」，圖中只畫最常見的上傳確認失敗。
- 依據：`backend/docker-compose.prod.yml`、`deploy/ci/backend-bundle.sh`（新增的 `deploy/backup/db-backup.sh` 尚未實作）。

## 元件互動時序

本次沒有前端，也沒有 HTTP API，所以不畫前後端互動時序圖，改畫備份與還原演練兩段的元件互動。

```mermaid
sequenceDiagram
    participant Cron as crontab
    participant Script as db-backup.sh
    participant Db as littleduck-db
    participant Crypt as 加密容器
    participant Rclone as rclone 容器
    participant Remote as 異地儲存

    Cron->>Script: 每日執行
    Script->>Script: 檢查容器名稱、flock
    Script->>Db: docker exec pg_dump -Fc
    Db-->>Crypt: dump 管線
    Crypt-->>Script: 密文寫成 .partial 再改名
    Script->>Script: 產生 .sha256
    Script->>Rclone: copy 密文與校驗檔
    Rclone->>Remote: 上傳
    Script->>Rclone: lsf 確認兩檔存在
    Rclone-->>Script: 檔案清單
    Script->>Rclone: 刪除超過 M 份的舊檔
    Script->>Script: 刪除本機超過 N 份的舊檔
```

```mermaid
sequenceDiagram
    participant Op as 維運者
    participant Drill as db-restore-drill.sh
    participant Rclone as rclone
    participant Temp as 臨時 postgres:16

    Op->>Rclone: 取回最新密文與校驗檔
    Op->>Drill: 指定備份檔與私鑰
    Drill->>Drill: 比對 sha256
    Drill->>Temp: docker run --network none
    Drill->>Temp: 解密後 pg_restore
    Temp-->>Drill: 各資料表筆數
    Drill->>Temp: docker rm -f
    Drill-->>Op: 筆數與 DRILL OK
    Op->>Op: 與 Production 筆數比對並寫入 runbook
```

- 演練在 user 本機執行，私鑰不上主機（D7）；臨時容器在成功與失敗時都會被移除（`trap`）。
- 依據：同上。

## Risks / Trade-offs

- [主機記憶體吃緊] → pg_dump 在既有的 `littleduck-db` 內執行（受它的 512M 上限約束）；加密與 rclone 容器各加 `--memory 128m`；排程選在離峰時段。
- [`deploy` 不能用 crontab] → 第一個維運任務先檢查，不能用就停下修訂提案（D1）。
- [私鑰遺失則備份全部無法還原] → runbook 寫明私鑰至少兩處離線保存；演練同時驗證私鑰可用。
- [備份失敗沒有人知道] → 本次只寫記錄檔；runbook 寫明每週檢查方式（`tail backups/backup.log` 與異地檔案日期），主動告警另開 issue。
- [CD 的 scp 覆寫部署目錄] → 備份檔、設定放在 `backups/`、`backup/` 子目錄，不在部署包內，不會被覆寫。
- [維運網關可讀到備份目錄] → `ops/host-ops.toml` 的 `read_paths` 含整個 `/opt/littleduck-api`，備份是密文，但 `backup/` 內有異地憑證；建議另開小 PR 把 `/opt/littleduck-api/backup` 加進 `deny_paths`（見部署備註）。
- [演練紀錄要在合併後才寫得出來] → 演練需要 Production 已部署、已有真實備份，所以紀錄只能在合併後補一個只改 `docs/` 的小 PR。

## Migration Plan

1. 合併後，依 runbook 第 5 節 Deploy `production`，把 `db-backup.sh` 帶到主機。
2. 在主機建立 `backup/` 設定與異地憑證，先手動執行一次，確認本機與異地都有檔案。
3. 安裝 crontab，隔天確認排程有產生新檔。
4. 演練還原一次，補 runbook 的演練紀錄（另開小 PR）。

**回滾**：`crontab -e` 移除該行即可停止備份；腳本與設定留在主機上無害。沒有 schema 或 API 變動。

## 部署備註

- 新增的主機設定只在 `/opt/littleduck-api/backup/` 底下（D6），不動 api 的 `.env`，也不需要新的 CI secret。
- 建議後續調整 `ops/host-ops.toml`：`api-production` 的 `deny_paths` 加 `/opt/littleduck-api/backup`，避免維運網關讀到異地憑證。

## 執行驗證觀察點

腳本不屬於 api 或前端服務，CLAUDE.md 的啟動流程起來的容器名稱（`ld-check-…`）不在允許清單內，所以觀察點直接跑腳本與測試（需要 Docker 與網路來拉 `postgres:16`、rclone 與加密工具映像）。在 worktree 根目錄執行：

1. `sh deploy/backup/test-db-backup.sh; echo "exit=$?"` → 最後兩行為 `PASS` 與 `exit=0`
2. `BACKUP_DB_CONTAINER=mygo-db sh deploy/backup/db-backup.sh deploy/backup/backup.env.example; echo "exit=$?"` → stderr 有拒絕訊息並點名 `mygo-db`，`exit=` 不是 `0`
3. `docker ps -a --format '{{.Names}}' | grep -c -E '^littleduck-(db-test|restore-drill)'` → `0`（測試與演練的臨時容器都已清除）

## 變異測試目標

本專案尚未設定變異測試指令，integrator 會記為略過；仍標出本次的關鍵邏輯：

- `deploy/backup/db-backup.sh`：容器名稱允許清單檢查、上傳確認失敗時不輪替、輪替只刪符合命名且超過份數的檔案。
- `deploy/backup/db-restore-drill.sh`：校驗值比對、臨時容器的清理。

## 已確認的決策（2026-12-06）

| 問題 | user 的決定 | 落在 |
|------|-------------|------|
| Q1 異地儲存 | Cloudflare R2，用 rclone 上傳；bucket 與 API token 由 user 自行建立 | D4 |
| Q2 加密 | age 非對稱加密；主機只放公鑰，私鑰由 user 離線保存至少兩處 | D3 |
| Q3 保留與排程 | 本機 3 份、R2 14 份；每日台灣時間 04:00（主機為 UTC 時 cron 寫 `0 20 * * *`） | D5 |
| Q4 還原演練 | 在 user 本機（WSL＋Docker）做，私鑰不上主機 | D7 |

## Open Questions

無。
