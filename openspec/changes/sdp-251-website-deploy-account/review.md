# 程式碼審查：sdp-251-website-deploy-account

## 第 1 輪 — PR 前 — 2026-12-12

- **範圍**：origin/main...HEAD（第 1 輪）
- **已審到**：1ffd61d378ff1e59e8a5cebfbf4774b746886ea0
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：`.woodpecker/cd-backend-production.yaml`、`.woodpecker/cd-backend-staging.yaml`、`.woodpecker/cd-frontend-production.yaml`、`.woodpecker/cd-frontend-staging.yaml`、`deploy/backup/db-backup.sh`、`deploy/maintenance/journald-littleduck.conf`、`deploy/woodpecker/docker-compose.yml`

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | reviewer | 中 | 高 | `openspec/changes/sdp-251-website-deploy-account/specs/ci-server/spec.md:22-24` | proposal「Capabilities › ci-server：移除『過渡期仍引用舊 secret』的情境」；ci-server › 部署 SSH 金鑰對應單一主機帳號 | proposal 說要移除，但 MODIFIED Requirement 仍保留「Scenario: 過渡期 CD 不中斷」（流水線仍引用 `deploy_ssh_key`），與同一 Requirement 第 6 行「MUST NOT 再引用 `deploy_ssh_key`」及第 26-28 行的 Scenario 矛盾；歸檔時會整段取代主規格，留下不可能成立的 Scenario。`openspec validate --strict` 不檢查語意 | PR 備註（歸檔前刪除第 22-24 行） |
| 2 | BE | reviewer | 低 | 高 | `docs/cicd.md:277`、`docs/cicd.md:295-296`、`docs/deployment-runbook.md:82` | tasks 2.1、2.2；design 決策 5 | runbook 第 2 節已不再產生舊的 `ci_deploy` 金鑰，但 cicd.md 的 `deploy_ssh_key` 列「值」欄仍指向「runbook 第 2 節產生的私鑰」，「建立範例」仍有以 `ci_deploy` 檔建立 `deploy_ssh_key` 的一行，照文件重建會失敗或建出不再被引用的 secret；runbook 第 1 節第 8 步要求 10 個 secret，cicd.md 表格列 11 個 | PR 備註（刪除或標註該範例行為過渡期不需新建；值欄改指舊金鑰；第 8 步註明 `deploy_ssh_key` 不需建立） |
| 3 | BE | reviewer | 中 | 中 | `openspec/changes/sdp-251-website-deploy-account/tasks.md:63-64`（3.2、3.3）；`docs/db-backup-runbook.md:58,239`、`docs/disk-maintenance-runbook.md:17` | design「Risks › 文件先於主機現況」；host-disk-maintenance › 每週自動清理 | SDP-253 前 `db-backup.sh`、`docker-prune.sh` 的 crontab 仍在 `deploy` 下，會寫 `/opt/littleduck-api/backups/`（700）與 `maintenance/`。3.2 以 root 重跑帳號腳本把 `deploy` 留下的檔案改為 `website-deploy` 擁有，若涵蓋這兩個目錄，`deploy` 的每日備份與每週清理會靜默失敗；3.3–3.8 都沒檢查 `deploy` 校正後仍可寫 | PR 備註（3.2 後以 root 唯讀確認 `sudo -u deploy test -w /opt/littleduck-api/backups && sudo -u deploy test -w /opt/littleduck-api/maintenance`，或註明 SDP-253 前這兩處保持 `deploy` 可寫） |

- **結果**：通過
