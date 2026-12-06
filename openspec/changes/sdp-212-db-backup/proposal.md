# Proposal：Production 資料庫備份排程與還原演練（SDP-212）

## Why

Production 資料庫（容器 `littleduck-db`）目前沒有任何 pg_dump 排程，也沒有還原流程。主機或 volume 一旦損毀，贊助紀錄、留言、文章等資料會全部遺失，而且無從驗證能否復原。SDP-190 的資安盤點把這項列為第 6 項，本 issue 獨立處理。

## What Changes

- 新增主機端備份腳本 `deploy/backup/db-backup.sh`：
  - 以 `docker exec littleduck-db pg_dump` 取出 custom format 的 dump，**在寫入磁碟前就以 age 公鑰加密**；主機只放公鑰，私鑰由 user 離線保存；
  - 每日台灣時間 04:00 執行，本機保留最近 3 份、異地保留最近 14 份；
  - 用 `rclone` 容器上傳到 Cloudflare R2（非公開 bucket），確認上傳成功才執行輪替；
  - 只接受 `littleduck-db` 開頭的容器名稱，碰不到 mygo_v2_anon 的任何資源；
  - 備份目錄 700、檔案 600，異地憑證放在獨立的 `backup.env`，不放進 api 容器讀的 `.env`。
- 新增還原演練腳本 `deploy/backup/db-restore-drill.sh`（在 user 本機執行，私鑰不上主機）：把一份加密備份解密後還原到臨時、無網路的 `postgres:16` 容器，輸出各資料表筆數，結束後一律移除臨時容器。
- 新增本機測試 `deploy/backup/test-db-backup.sh`（沿用 `deploy/ci/test-*.sh`、`deploy/edge/test-*.sh` 的慣例，需要 Docker），涵蓋備份、加密、輪替、上傳、名稱防護與還原演練。
- 新增 `deploy/backup/backup.env.example`，只列變數名稱與說明，不含值。
- `deploy/ci/backend-bundle.sh` 把 `db-backup.sh` 一併放進部署包，CD 部署時同步到 `/opt/littleduck-api/`，腳本更新跟著正常發布走。
- 新增還原 runbook `docs/db-backup-runbook.md`（備份機制、主機初次設定、排程安裝、還原步驟、演練步驟與演練紀錄表），並從 `docs/deployment-runbook.md` 加連結。
- 維運（合併後）：在 Production 主機建立備份目錄與 `backup.env`，手動跑第一次備份並確認 R2 看得到，接著安裝 crontab 排程；最後由 user 在本機實際演練還原一次。

不是破壞性變更：沒有 API、資料表或既有部署行為的變動。

## Capabilities

### New Capabilities

- `db-backup`：Production 資料庫的定時加密備份、本機與異地保留、存取權限，以及還原演練的行為契約。

### Modified Capabilities

無。`backend-deployment` 規範的是映像與 compose 環境，本次不改它的需求；部署包多帶一支腳本屬實作細節。

## Impact

### 預計修改的檔案範圍

| 檔案 | 動作 | 端 |
|------|------|----|
| `deploy/backup/db-backup.sh` | 新增 | [BE] |
| `deploy/backup/db-restore-drill.sh` | 新增 | [BE] |
| `deploy/backup/test-db-backup.sh` | 新增 | [BE] |
| `deploy/backup/backup.env.example` | 新增 | [BE] |
| `deploy/ci/backend-bundle.sh` | 修改：多複製一支腳本 | [BE] |
| `docs/db-backup-runbook.md` | 新增 | [BE] |
| `docs/deployment-runbook.md` | 修改：加連結 | [BE] |

- **不動** `backend/` 的 Go 程式碼、`backend/docker-compose*.yml`、`.woodpecker/`、`frontend/`。
- **並行判斷**：與其他 issue 的衝突點只有 `deploy/ci/backend-bundle.sh` 與 `docs/deployment-runbook.md`；同時改這兩個檔的 issue 不要並行。
- **寫入範圍**：`deploy/`、`docs/` 依主 repo 目前（SDP-213 暫時放寬）的後端子目錄設定歸 [BE]；worktree 內的 `CLAUDE.md` 仍是 `backend/`，派工前要確認後端 Agent 的寫入限制 hook 讀到放寬後的設定。
- **風險等級**：命中「高風險檔案樣式」的 `deploy/**`，整個變更判定為**高風險**。
- **API**：無。`openapi.yaml` 為 `paths: {}`。
- **相依**：主機要能拉 `rclone/rclone`、`alpine:3.21`（安裝 age）、`postgres:16` 的映像（見 design.md D3、D4）；R2 bucket 與 API token 由 user 自行建立。
- **個資**：備份內容含贊助者名稱與留言者名稱，加密與權限要求見 `specs/db-backup/spec.md`。
