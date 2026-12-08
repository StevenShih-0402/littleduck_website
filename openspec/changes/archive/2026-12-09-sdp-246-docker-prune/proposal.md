# Proposal：主機每週定期清理 Docker build cache（SDP-246）

## Why

Hetzner 主機的根磁碟（38G）在 2026-12-07 前後兩度滿到 100%，主要是 Woodpecker CI 與 CD 建置累積的 Docker build cache（約 23GB），目前沒有任何自動清理。磁碟滿時 Woodpecker agent 接不到工作，PR 的 CI 一直停在 pending；同一顆磁碟上的 Production 資料庫 `littleduck-db` 也可能寫入失敗。

## What Changes

- 新增主機端清理腳本 `deploy/maintenance/docker-prune.sh`：
  - 只執行 `docker builder prune -a -f --filter until=<保留時間>`，預設保留最近 168 小時（一週）的 build cache；
  - 保留時間可用 `PRUNE_UNTIL` 調整，但必須是 `<整數>h` 且不小於 `24h`，在任何 docker 指令之前檢查；
  - **永遠不執行** `docker volume prune`、`docker image prune`、`docker system prune`、`docker container prune`；
  - 清理前後各記一次 `df` 與 `docker system df`，輸出帶 UTC 時間戳；根磁碟用量達門檻（預設 85%）時多記一行 `WARN`；
  - `flock` 防重疊執行，清理失敗時非零退出。
- 新增本機測試 `deploy/maintenance/test-docker-prune.sh`：以假的 `docker` 指令記錄呼叫參數，不碰本機真實的 Docker 資料。
- 新增 journald 大小上限設定 `deploy/maintenance/journald-littleduck.conf`（`SystemMaxUse=200M`），由 user 以 sudo 放到主機的 `/etc/systemd/journald.conf.d/`。
- `deploy/ci/backend-bundle.sh` 把 `docker-prune.sh` 一併放進部署包，CD 部署時同步到 `/opt/littleduck-api/`。
- 新增 `docs/disk-maintenance-runbook.md`：排程內容、log 位置、手動清理步驟、磁碟滿時的處理順序與禁止事項。`docs/deployment-runbook.md` 加連結，並修正第 3 節「要定期 `docker image prune`」的舊說法。
- 維運（合併後）：Deploy production 帶上腳本；在主機建立 log 目錄、手動跑第一次清理；在 `deploy` 帳號的 crontab 安裝每週排程（台灣時間週日 05:00）；user 以 sudo 套用 journald 上限。

不是破壞性變更：沒有 API、資料表或既有部署行為的變動。

## Capabilities

### New Capabilities

- `host-disk-maintenance`：共用主機上 Docker build cache 的定期清理、journald 大小上限、清理紀錄，以及不得刪除 volume 與回滾用映像的安全界線。

### Modified Capabilities

無。`backend-deployment`、`ci-server` 的需求不變；部署包多帶一支腳本屬實作細節。

## Impact

### 預計修改的檔案範圍

| 檔案 | 動作 | 端 |
|------|------|----|
| `deploy/maintenance/docker-prune.sh` | 新增 | [BE] |
| `deploy/maintenance/test-docker-prune.sh` | 新增 | [BE] |
| `deploy/maintenance/journald-littleduck.conf` | 新增 | [BE] |
| `deploy/ci/backend-bundle.sh` | 修改：多複製一支腳本 | [BE] |
| `docs/disk-maintenance-runbook.md` | 新增 | [BE] |
| `docs/deployment-runbook.md` | 修改：導覽加連結、更正第 3 節的磁碟說明 | [BE] |

- **不動** `backend/` 的 Go 程式碼、`backend/docker-compose*.yml`、`.woodpecker/`、`frontend/`、`ops/host-ops.toml`。
- **並行判斷**：與其他 issue 的衝突點只有 `deploy/ci/backend-bundle.sh` 與 `docs/deployment-runbook.md`；同時改這兩個檔的 issue 不要並行。
- **寫入範圍**：[BE] 任務寫在 `deploy/`、`docs/`。主 repo `CLAUDE.md` 的「後端子目錄」目前只有 `backend/`，後端 Agent 的寫入限制 hook 會擋下。user 已確認（2026-12-09）比照 SDP-212：主對話派後端 Agent 前暫改為 `backend/、deploy/、docs/`，合併後還原。
- **風險等級**：命中「高風險檔案樣式」的 `deploy/**`，整個變更判定為**高風險**。
- **API**：無。`openapi.yaml` 為 `paths: {}`。
- **影響其他專案**：`docker builder prune` 作用於整台主機的 Docker，會一起清掉 mygo_v2_anon 超過一週的 build cache（只讓下次建置變慢，不影響運行中的服務）；user 已確認接受（2026-12-09）。
