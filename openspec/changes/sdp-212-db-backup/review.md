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

## 第 2 輪 — PR 中 — 2026-12-07

- **範圍**：origin/main...HEAD（PR 中第 1 輪）
- **已審到**：e0a759f520d850ad91471b77920538167253b2d5（收尾 HEAD）
- **審查指令**：
  - PR 中：CI 全綠（`ci/woodpecker/pr/ci-backend`、`ci/woodpecker/pr/ci-frontend`）；`/code-review high /home/steven/side_projects/littleduck_website/wt/sdp-212-db-backup origin/main...HEAD`；/security-review 已跑（`claude -p "/security-review"`，無達門檻的漏洞，1 條強化備註）；reviewer 評定模式（已派）
- **高風險檔案**：`deploy/backup/db-backup.sh`、`deploy/backup/db-restore-drill.sh`、`deploy/backup/test-db-backup.sh`、`deploy/backup/backup.env.example`、`deploy/ci/backend-bundle.sh`（命中 `deploy/**`）
- **風險等級**：高 — 命中高風險檔案樣式 `deploy/**`；非破壞性 API 變更；/security-review 無成立的漏洞

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | /code-review | 中 | 高 | `docs/db-backup-runbook.md:45-55`、`:70` | tasks 3.2；定時產生加密備份 | runbook 2.3 沒建 `backups/`，crontab 的 `>> backups/backup.log` 在腳本啟動前就因目錄不存在失敗，照 runbook 先裝 cron 會每晚靜默不備份（本次 tasks 4.3 先手動備份，不受影響）。建議 2.3 加 `mkdir -p -m 700 /opt/littleduck-api/backups` | PR 備註 |
| 2 | BE | /code-review | 中 | 高 | `docs/db-backup-runbook.md:113-119` | tasks 3.2 | Production 還原的 `pg_restore --clean --if-exists --exit-on-error` 沒有 `--single-transaction`，串流中斷時已 DROP 的表無法回復。建議加 `--single-transaction` | PR 備註 |
| 3 | BE | /code-review | 低 | 高 | `deploy/backup/db-backup.sh:27-29` | 無 | env 檔參數為不含斜線的相對路徑時，POSIX `.` 查 PATH，dash 報 not found 並非零退出。建議 source 前轉絕對路徑 | PR 備註 |
| 4 | BE | /code-review、/security-review | 低 | 中 | `deploy/backup/db-backup.sh:11`、`:84-85`；`deploy/backup/db-restore-drill.sh:12`、`:66-67`；`docs/db-backup-runbook.md:18`、`:37`、`:116-117` | tasks 1.2 | `alpine:3.21` 為 tag，age 每次以 `apk add` 安裝未釘版本：鏡像站不可用時當天無備份；供應鏈強化建議（apk 有驗簽） | PR 備註 |
| 5 | BE | /code-review | 低 | 高 | `deploy/backup/db-restore-drill.sh:65-71` | tasks 2.1 | 解密失敗時 pg_restore 先因空輸入失敗，訊息顯示「還原失敗」而非「解密失敗」 | PR 備註 |
| 6 | BE | /code-review | 低 | 中 | `docs/db-backup-runbook.md:16`、`:45-72` | tasks 3.2 | runbook 設定步驟沒要求先部署、確認 `/opt/littleduck-api/db-backup.sh` 存在（本次 tasks 4.1 已先部署） | PR 備註 |
| 7 | BE | /code-review | 低 | 中 | `deploy/backup/test-db-backup.sh:118`、`:137`、`:149`、`:157`、`:161` | 無 | `VAR=x run_backup` 在 sh 為 bash 時設定殘留，造成後續段誤報失敗；dash 下正常 | PR 備註 |

- **結果**：通過

## 第 3 輪 — PR 前 — 2026-12-07

- **範圍**：e0a759f520d850ad91471b77920538167253b2d5..HEAD（退回第 1 次修正後的增量）
- **已審到**：4f6b2b00475d3a40c9f5311a999a4884b50be783
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）。核對第 2 輪 #1、#2：皆已修正（`--single-transaction` 與 `--clean --if-exists`、`--exit-on-error`、stdin 管線輸入相容）
- **高風險檔案**：無（本輪增量只動 `docs/db-backup-runbook.md`、`tasks.md`、`handoff.md`；整個變更仍命中 `deploy/**`）

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | reviewer | 低 | 中 | `openspec/changes/sdp-212-db-backup/tasks.md:45`（4.2）；`docs/db-backup-runbook.md:47` | tasks 4.2；備份檔與憑證的存取權限 | `mkdir -p -m 700` 只對新建目錄套用權限；`backup/`（憑證）若事先以 755 存在，不會被收緊為 700（原本的 `chmod 700` 會）。建議 mkdir 後補 `chmod 700 /opt/littleduck-api/backup /opt/littleduck-api/backups` | PR 備註 |

- **結果**：通過

## 第 4 輪 — PR 中 — 2026-12-08

- **範圍**：e0a759f520d850ad91471b77920538167253b2d5..HEAD（上一輪 PR 中的收尾 HEAD 之後的增量）
- **已審到**：d985c6fef863a51bc848473ca2a9e9dfcfa1c3cd（收尾 HEAD）。註：第 3 輪記錄的 `4f6b2b0` 為重切前的 commit，已不在分支上；之後的增量起點以本輪的 `d985c6f` 為準
- **審查指令**：
  - PR 中：CI 全綠（pipeline 97：`ci/woodpecker/pr/ci-backend`、`ci/woodpecker/pr/ci-frontend`；先前 pipeline 96 因 CI 主機磁碟滿停在 pending，清理後以空 commit 重新觸發）；`/code-review high /home/steven/side_projects/littleduck_website/wt/sdp-212-db-backup e0a759f520d850ad91471b77920538167253b2d5..HEAD`；/security-review 已跑（`claude -p "/security-review"`，無達門檻的漏洞，2 條強化備註）；reviewer 評定模式（已派）
- **高風險檔案**：本輪增量無；整個變更命中 `deploy/**`（`deploy/backup/db-backup.sh`、`deploy/backup/db-restore-drill.sh`、`deploy/backup/test-db-backup.sh`、`deploy/backup/backup.env.example`、`deploy/ci/backend-bundle.sh`）
- **風險等級**：高 — 命中高風險檔案樣式 `deploy/**`；非破壞性 API 變更；/security-review 無成立的漏洞

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | /code-review | — | — | `tasks.md:45`、`docs/db-backup-runbook.md:58` | tasks 4.2 | `mkdir -p -m 700` 不收緊既有目錄 | 不成立：重複第 3 輪 #1 |
| 2 | BE | /code-review | 低 | 中 | `review.md` 第 3 輪「已審到」、`handoff.md` 重檢紀錄 | 無（流程紀錄） | 第 3 輪「已審到 4f6b2b0」與重檢紀錄的 `298d320` 是重切前的 commit，已不在分支上。本輪已改記收尾 HEAD `d985c6f` | PR 備註（主對話已於本輪處理） |
| 3 | BE | /code-review | 低 | 高 | `docs/db-backup-runbook.md:58`、`:76`、`:87`、`:94-95`；`tasks.md` 4.2–4.4 | tasks 3.2、4.2 | runbook 與 tasks 寫死 `/opt/littleduck-api/backups`，腳本實際用 backup.env 的 `BACKUP_DIR`；改了 `BACKUP_DIR` 時 log 目錄與每週檢查會指到別處。建議 2.3 註明此路徑須等於 `BACKUP_DIR` | PR 備註 |
| 4 | BE | /code-review | 低 | 高 | `docs/db-backup-runbook.md:55-61` | tasks 3.2 | mkdir 段落插在三檔表格與私鑰檢查之間，「這些檔案」讀起來像指 `backups/`。建議移到私鑰檢查之後 | PR 備註 |
| 5 | BE | /code-review | 低 | 高 | `deploy/backup/db-restore-drill.sh:69`；`docs/db-backup-runbook.md:124`、`:147` | tasks 2.1、3.2 | 演練不驗證 Production 還原用的 `--clean --if-exists --single-transaction`。建議演練也加 `--single-transaction`，或在 runbook 第 7 節註明 | PR 備註 |
| 6 | BE | /security-review | — | — | `deploy/backup/db-backup.sh:84-85`、`deploy/backup/db-restore-drill.sh:66-67` | tasks 1.2 | 執行時 `apk add age`，演練容器同時掛私鑰 | 不成立：重複第 2 輪 #4 |
| 7 | BE | /security-review | — | — | `deploy/backup/db-backup.sh`、`deploy/backup/db-restore-drill.sh:37` | 無 | age 不證明備份來源、`.sha256` 不防竄改 | 不成立：本輪增量未改加密與校驗機制，且 security-review 自評未達門檻（偽造需正式主機上的 R2 寫入憑證） |

- **結果**：通過
