# Tasks：sdp-212-db-backup

> 已確認的決策見 design.md「已確認的決策」：
>
> - 異地儲存：Cloudflare R2，用 rclone 上傳
> - 加密：age 非對稱加密，私鑰不上主機
> - 保留份數：本機 3 份、R2 14 份
> - 排程：每日台灣時間 04:00
> - 還原演練：在 user 本機做
>
> 本次沒有前端任務。所有 [BE] 任務都寫在 `deploy/`、`docs/`（依主 repo 暫時放寬的後端子目錄設定，SDP-213）；`backend/` 的 Go 程式碼不變，但完成每項後仍在 `backend/` 跑 `gofmt -l .`（無輸出）與 `go vet ./...`，確認沒有誤動。
>
> 腳本一律 POSIX `sh`（與 `deploy/ci/*.sh` 相同），開頭 `set -eu`，檔頭註解寫用途與用法。

## 1. 備份腳本

- [x] 1.1 [BE] 新增 `deploy/backup/backup.env.example`（列 design.md D6 的變數名稱與說明；`BACKUP_KEEP_LOCAL=3`、`BACKUP_KEEP_REMOTE=14` 可寫預設值，憑證與 bucket 名稱不寫值），以及一段 R2 用 `rclone.conf` 的範例說明（`provider = Cloudflare`、endpoint 樣式、`no_check_bucket = true`，金鑰欄位留空）。同時寫 `deploy/backup/db-backup.sh` 的第一段：讀設定（環境變數優先於 env 檔）、容器名稱允許清單檢查（在任何 docker 指令之前）、`umask 077`、`flock`、`docker exec` pg_dump 經管線送進 `alpine:3.21`＋`age -R` 容器加密，寫成 `.partial` 再改名為 `*.dump.age`、產生 `.sha256`、備份目錄 700／檔案 600、失敗時清掉暫存檔並非零退出。同時新增 `deploy/backup/test-db-backup.sh`（測試金鑰以 `age-keygen` 臨時產生，不進版控），先涵蓋：拒絕 `mygo-db`（且未呼叫 docker）、備份成功、權限、目錄內沒有明文 dump、dump 失敗不留 `.partial`。（變異測試目標：`deploy/backup/db-backup.sh` 的容器名稱檢查）驗證：在 worktree 根目錄 `sh deploy/backup/test-db-backup.sh` 最後一行為 `PASS`。 — 已完成：脚本、env 範例與測試（本機備份段）通過
- [x] 1.2 [BE] `db-backup.sh` 加上異地上傳與輪替：rclone 容器上傳密文與校驗檔、以 `lsf` 確認兩檔存在、異地保留 `BACKUP_KEEP_REMOTE` 份、本機保留 `BACKUP_KEEP_LOCAL` 份、只刪符合命名的檔案、永遠保留最新一份、份數小於 1 視為設定錯誤、上傳或確認失敗時不刪任何檔案。工具映像釘固定版本，加密與 rclone 容器加 `--memory 128m`。測試補上：超過份數只刪最舊、不刪不符命名的檔案、上傳失敗不輪替（rclone 以本機路徑 remote 模擬異地）。（變異測試目標：`deploy/backup/db-backup.sh` 的上傳確認與輪替）驗證：`sh deploy/backup/test-db-backup.sh` 最後一行為 `PASS`。

## 2. 還原演練

- [x] 2.1 [BE] 新增 `deploy/backup/db-restore-drill.sh <加密備份> <私鑰檔>`（在 user 本機執行；解密用 `alpine:3.21`＋`age -d -i`，私鑰唯讀掛載）：比對 `.sha256`、起 `littleduck-restore-drill-<時間戳>`（`postgres:16`、`--network none`、`--memory 256m`、不掛 volume）、解密後 `pg_restore --exit-on-error --no-owner`、輸出各資料表 `count(*)`、最後一行 `DRILL OK`、`trap` 保證移除臨時容器；私鑰路徑不得出現在輸出中。另提供 `--print-count-sql` 模式，只印出演練使用的同一段唯讀筆數查詢 SQL（只有 SELECT），供任務 4.5 對 Production 查詢比對。測試補上：演練後筆數與灌入資料一致、校驗值不符時拒絕且不起容器、還原失敗時臨時容器仍被移除。（變異測試目標：`deploy/backup/db-restore-drill.sh` 的校驗比對與清理）驗證：`sh deploy/backup/test-db-backup.sh` 最後一行為 `PASS`，且 `docker ps -a --format '{{.Names}}' | grep -c -E '^littleduck-(db-test|restore-drill)'` 為 `0`。

## 3. 部署包與文件

- [x] 3.1 [BE] `deploy/ci/backend-bundle.sh` 把 `deploy/backup/db-backup.sh` 一併複製進 `bundle/`（staging、production 都帶，排程只裝在 production）；檔頭註解同步更新。驗證：在 worktree 根目錄 `printf 'ghcr.io/x/littleduck-api:0.0.0-test\n' > .image-ref && API_HOST=api.example.com sh deploy/ci/backend-bundle.sh production && test -f bundle/db-backup.sh && echo ok`（需要 `envsubst`），跑完刪除 `bundle/` 與 `.image-ref`，`git status` 不得留下它們。
- [x] 3.2 [BE] 新增 `docs/db-backup-runbook.md`：備份機制（含資料流簡述與檔名規則）、主機初次設定（`backup/` 三個檔案的放法與權限；R2 bucket 不開公開存取與 `r2.dev`、API token 只限該 bucket 的 Object Read & Write；`age-keygen` 產生金鑰對，主機只放公鑰，私鑰離線保存至少兩處）、安裝與移除 crontab（台灣時間 04:00 與主機時區的換算）、手動備份、每週檢查方式、從異地取回並還原到 Production 的步驟（含先停 api、還原後健康檢查）、還原演練步驟（在 user 本機：rclone 容器取回、`db-restore-drill.sh`、與 Production 筆數比對）、空的演練紀錄表（欄位：日期、備份檔、資料表筆數比對、結果）。並在 `docs/deployment-runbook.md` 開頭的章節導覽與第 6 節「回滾」的資料庫段落加連結。驗證：runbook 中出現的腳本用法與 `db-backup.sh`、`db-restore-drill.sh` 檔頭的用法一致（`grep -n 'db-backup.sh\|db-restore-drill.sh' docs/db-backup-runbook.md` 逐條比對），且 `grep -n db-backup-runbook docs/deployment-runbook.md` 有結果。

## 4. 維運

> 全部在合併後執行（`ops-post`）。秘密只寫名稱，指令中不出現值。
>
> 前置（user 自行完成，不在 ldops 管理範圍）：
>
> 1. 建立 R2 bucket：不開公開存取，也不開 `r2.dev`。
> 2. 建立 API token：Object Read & Write，範圍只限這個 bucket。
> 3. 在本機用 `age-keygen` 產生金鑰對，私鑰離線保存至少兩處。
> 4. 在本機準備好主機要用的三個檔案：
>    - `backup.env`：`BACKUP_KEEP_LOCAL=3`、`BACKUP_KEEP_REMOTE=14`；
>    - `rclone.conf`：R2 的寫入憑證；
>    - `recipients.txt`：**只有公鑰**。
> 5. 另備一份本機演練用的 `rclone.conf`。

- [ ] 4.1 [OPS:post][service-ops] woodpecker：對合併後 `main` 最近一次成功的 push pipeline 觸發 Deploy `production`，讓 `db-backup.sh` 隨部署包到 `/opt/littleduck-api/`，並確認 `cd-backend-production` 的 smoke 通過 — 手動：woodpecker-cli pipeline deploy --branch main StevenShih-0402/littleduck_website last production
- [ ] 4.2 [OPS:post][host-ops] api-production：確認 `deploy` 帳號可用 crontab，並記下主機時區（`date '+%Z %z'`，4.4 換算用）。建立 `/opt/littleduck-api/backup` 與 `/opt/littleduck-api/backups`（皆 700，後者放備份檔與 backup.log，crontab 的重導向需要它先存在），放入 user 準備的 `backup.env`、`rclone.conf`、`recipients.txt`（600），確認目錄內沒有 age 私鑰（不含 `AGE-SECRET-KEY`），最後跑健康檢查（`ops/host-ops.toml` 的 health） — 手動：ssh littleduck-hetzner 'crontab -l 2>&1 | grep -q "not allowed" && echo CRONTAB_DENIED; date "+%Z %z"; mkdir -p -m 700 /opt/littleduck-api/backup /opt/littleduck-api/backups' && scp <本機 backup.env 路徑> <本機 rclone.conf 路徑> <本機 recipients.txt 路徑> littleduck-hetzner:/opt/littleduck-api/backup/ && ssh littleduck-hetzner 'chmod 600 /opt/littleduck-api/backup/* && ! grep -rl AGE-SECRET-KEY /opt/littleduck-api/backup && echo NO_PRIVATE_KEY' && curl -fsS https://api.stevenshih-littleduck.com/health
- [ ] 4.3 [OPS:post][host-ops] api-production：手動執行第一次備份，確認 `backups/` 有一份 `*.dump.age` 與 `.sha256`（權限 600），R2 也列得到同名兩個檔案，並跑健康檢查 — 手動：ssh littleduck-hetzner 'sh /opt/littleduck-api/db-backup.sh /opt/littleduck-api/backup/backup.env && ls -l /opt/littleduck-api/backups' && curl -fsS https://api.stevenshih-littleduck.com/health
- [ ] 4.4 [OPS:post][host-ops] api-production：在 `deploy` 的 crontab 安裝每日台灣時間 04:00 的排程。主機為 UTC 時寫 `0 20 * * *`（前一日 UTC 20:00）；不是 UTC 時依 4.2 記下的 `%z` 換算。隔天確認 `backups/` 多一份新檔，且 `backup.log` 最後一筆為成功 — 手動：ssh littleduck-hetzner '(crontab -l 2>/dev/null; echo "0 20 * * * sh /opt/littleduck-api/db-backup.sh /opt/littleduck-api/backup/backup.env >> /opt/littleduck-api/backups/backup.log 2>&1") | crontab - && crontab -l'
- [ ] 4.5 [OPS:post][host-ops] api-production：在 4.3 的備份完成後盡快、以唯讀查詢取得 Production 各資料表筆數，交給 user 做 4.6 的比對。只執行 `db-restore-drill.sh --print-count-sql` 印出的 SELECT，不寫入 — 手動：sh deploy/backup/db-restore-drill.sh --print-count-sql | ssh littleduck-hetzner 'docker exec -i littleduck-db sh -c "psql -U \"\$POSTGRES_USER\" -d \"\$POSTGRES_DB\" -At"'
- [ ] 4.6 [OPS:post][host-ops] user 本機（WSL＋Docker）：還原演練一次。由 user 手動執行，不派維運 Agent，私鑰不上主機。從 R2 取回 4.3 的密文與 `.sha256`，執行 `db-restore-drill.sh`，確認 `DRILL OK`，再與 4.5 的筆數逐表比對；4.3 之後才新增的資料可能造成少量差異，要在紀錄中註明。結果交給主對話 — 手動：mkdir -p drill && docker run --rm -v <本機演練用 rclone.conf 路徑>:/config/rclone/rclone.conf:ro -v "$PWD/drill":/data rclone/rclone:<與腳本相同的版本> copy --include '<備份檔名>*' <BACKUP_REMOTE> /data && sh deploy/backup/db-restore-drill.sh drill/<備份檔名> <私鑰檔路徑>

## Workflow follow-up

- 4.6 完成後，另開只改 `docs/db-backup-runbook.md` 的小 PR，在演練紀錄表追加一列（日期、備份檔、筆數比對、結果），滿足 issue 的「紀錄寫進 runbook」。
- 另開小 PR 把 `/opt/littleduck-api/backup` 加進 `ops/host-ops.toml` `api-production` 的 `deny_paths`（design.md 部署備註）。
