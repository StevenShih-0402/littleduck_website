# 程式碼審查：sdp-212-db-backup

## 第 1 輪 — PR 前 — 2026-12-06

- **範圍**：origin/main...HEAD（第 1 輪）
- **已審到**：1d8f66f401e8e475b98d2841bd032a439defaad5
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：`deploy/backup/db-backup.sh`、`deploy/backup/db-restore-drill.sh`、`deploy/backup/test-db-backup.sh`、`deploy/backup/backup.env.example`、`deploy/ci/backend-bundle.sh`（命中 `deploy/**`）

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | reviewer | 中 | 高 | `deploy/backup/test-db-backup.sh:80-99`、`:116-123`、`:146-152`（對照 `deploy/backup/db-backup.sh:36`、`:81-88`、`:104-109`） | 只備份網站的資料庫容器 › 預設備份 Production 容器；定時產生加密備份 › 備份失敗不留半成品；tasks 1.2「以 `lsf` 確認兩檔存在」 | 三處行為沒有測試：(a) 未設 `BACKUP_DB_CONTAINER` 時的預設值；(b) 加密失敗（age 非零退出）不留半成品；(c) 刪掉 `lsf` 存在性確認測試仍通過，design 標的變異目標沒被測到 | PR 備註 |
| 2 | BE | reviewer | 低 | 高 | `deploy/backup/db-restore-drill.sh:37` | 還原演練 › 校驗值不符 | `sha256sum -c` 核對 `.sha256` 內記錄的檔名而非傳入的 `$backup`：備份改名後會誤判不符；同目錄有記錄名稱的完好檔時會驗那個檔、還原傳入的檔。建議直接比對雜湊值 | PR 備註 |
| 3 | BE | reviewer | 低 | 高 | `deploy/backup/db-backup.sh:91-93` | 定時產生加密備份 › 備份失敗不留半成品 | 密文先 `mv` 成正式檔名才產生 `.sha256`；校驗失敗時留下沒有校驗檔、卻計入輪替份數的 `*.dump.age` | PR 備註 |
| 4 | BE | reviewer | 低 | 高 | `docs/db-backup-runbook.md:70`；`tasks.md:47`（4.4） | 備份檔與憑證的存取權限 | `backup.log` 由 crontab `>>` 建立，腳本的 `umask 077` 尚未生效，權限可能是 644 而非 600。建議 cron 行前加 `umask 077;` | PR 備註 |
| 5 | BE | reviewer | 低 | 中 | `specs/db-backup/spec.md:11`；`deploy/backup/db-restore-drill.sh:42`、`:51` | 只備份網站的資料庫容器 | spec 說工具只操作 `littleduck-db*` 容器，但演練臨時容器叫 `littleduck-restore-drill-*`，歸檔後規格描述不精確。建議限定為「備份工具」或列為例外 | PR 備註 |

- **結果**：通過
