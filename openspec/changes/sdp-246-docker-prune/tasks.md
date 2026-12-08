# Tasks：sdp-246-docker-prune

> 決策見 design.md「Decisions」與「已自行決定的事項」。
>
> 本次沒有前端任務。所有 [BE] 任務都寫在 `deploy/`、`docs/`（user 已確認：主對話派工前把主 repo `CLAUDE.md` 的「後端子目錄」暫改為 `backend/、deploy/、docs/`，合併後還原，比照 SDP-212）；`backend/` 的 Go 程式碼不變，但完成每項後仍在 `backend/` 跑 `gofmt -l .`（無輸出）與 `go vet ./...`，確認沒有誤動。
>
> 腳本一律 POSIX `sh`（與 `deploy/backup/*.sh` 相同），開頭 `set -eu`，檔頭註解寫用途、用法與排程。測試**不得**呼叫真的 `docker`（會清掉本機 build cache）。

## 1. 清理腳本

- [x] 1.1 [BE] 新增 `deploy/maintenance/docker-prune.sh`（design.md D2、D3）：環境變數 `PRUNE_UNTIL`（預設 `168h`，須符合 `^[0-9]+h$` 且 >= 24）、`PRUNE_DISK_WARN_PCT`（預設 `85`，1–100 的整數）、`PRUNE_LOCK_FILE`（預設 `/tmp/littleduck-docker-prune.lock`），設定檢查在任何 docker 指令之前；`flock -n` 取鎖失敗時記錯誤並非零退出；清理前後記 `df -P /` 與 `docker system df`（逐行加 UTC 時間戳）；只執行 `docker builder prune -a -f --filter until=$PRUNE_UNTIL` 並記下 `Total reclaimed space`；清理失敗以 `ERROR:` 寫 stderr 並非零退出；清理後根磁碟用量 >= 門檻時記 `WARN`；最後記「清理完成」。腳本內不得出現 `volume prune`、`image prune`、`container prune`、`system prune`。同時新增 `deploy/maintenance/test-docker-prune.sh`，以放在 `PATH` 最前面的假 `docker` 記錄呼叫參數，涵蓋 design.md D5 的全部案例（含原始碼靜態 grep），結束時清掉暫存目錄、最後一行印 `PASS`。（變異測試目標：`deploy/maintenance/docker-prune.sh` 的 `PRUNE_UNTIL`／門檻檢查、失敗退出與取鎖）驗證：在 worktree 根目錄 `sh deploy/maintenance/test-docker-prune.sh` 最後一行為 `PASS`；`PRUNE_UNTIL=1h sh deploy/maintenance/docker-prune.sh` 非零退出；`grep -nE '(volume|image|container|system) prune' deploy/maintenance/docker-prune.sh` 無輸出。 — 已完成：docker-prune.sh 與 test-docker-prune.sh（21 個案例 PASS）
- [x] 1.2 [BE] 新增 `deploy/maintenance/journald-littleduck.conf`（design.md D6）：檔頭註解寫用途、放置路徑 `/etc/systemd/journald.conf.d/50-littleduck.conf`、需要 sudo、套用與回滾方式；內容 `[Journal]` 段只有 `SystemMaxUse=200M`。驗證：`grep -c '^SystemMaxUse=200M$' deploy/maintenance/journald-littleduck.conf` 為 `1`，且 `grep -n '^\[Journal\]' deploy/maintenance/journald-littleduck.conf` 有結果。 — 已完成

## 2. 部署包與文件

- [x] 2.1 [BE] `deploy/ci/backend-bundle.sh` 把 `deploy/maintenance/docker-prune.sh` 一併複製進 `bundle/`（staging、production 都帶，排程只裝在 production）；檔頭註解同步更新。驗證：在 worktree 根目錄 `printf 'ghcr.io/x/littleduck-api:0.0.0-test\n' > .image-ref && API_HOST=api.example.com sh deploy/ci/backend-bundle.sh production && test -f bundle/docker-prune.sh && test -f bundle/db-backup.sh && echo ok`（需要 `envsubst`），跑完刪除 `bundle/` 與 `.image-ref`，`git status` 不得留下它們。 — 已完成
- [x] 2.2 [BE] 新增 `docs/disk-maintenance-runbook.md`（design.md D7 的七節：用量來源、排程與紀錄檔、手動清理、每月檢查、磁碟滿時的處理順序、禁止事項與理由、journald 上限的套用與確認），排程行寫 `0 21 * * 6 sh /opt/littleduck-api/docker-prune.sh >> /opt/littleduck-api/maintenance/docker-prune.log 2>&1`，安裝方式要保留既有的備份行。並修改 `docs/deployment-runbook.md`：開頭導覽加連結；第 3 節「每次部署都會留下舊映像，要定期 `docker image prune`」改為指向新 runbook，並註明不要 `docker image prune -a`。驗證：runbook 中的腳本用法與環境變數名稱與 `docker-prune.sh` 檔頭一致（`grep -n 'docker-prune.sh\|PRUNE_' docs/disk-maintenance-runbook.md` 逐條比對）；`grep -n disk-maintenance-runbook docs/deployment-runbook.md` 有結果；`grep -n 'docker image prune' docs/deployment-runbook.md` 不再出現「要定期」的說法。 — 已完成

## 3. 維運

> 全部在合併後執行（`ops-post`）。沒有秘密。主機為 UTC；crontab 已有每日 `0 20 * * *` 的資料庫備份行，安裝時要保留。

- [ ] 3.1 [OPS:post][service-ops] woodpecker：對合併後 `main` 最近一次成功的 push pipeline 觸發 Deploy `production`，讓 `docker-prune.sh` 隨部署包到 `/opt/littleduck-api/`，並確認 `cd-backend-production` 的 smoke 通過（`woodpecker-cli` 觸發失敗時，改請 user 在 Woodpecker 網頁按 Deploy production，再以 L0 確認結果）
- [ ] 3.2 [OPS:post][host-ops] api-production：離峰時（避開台灣 04:00 備份）確認 `/opt/littleduck-api/docker-prune.sh` 存在；記下清理前的 `df -h /`、`docker system df`、`journalctl --disk-usage`；建立 `/opt/littleduck-api/maintenance`（700）；手動執行一次 `sh /opt/littleduck-api/docker-prune.sh >> /opt/littleduck-api/maintenance/docker-prune.log 2>&1`，確認紀錄檔最後一筆為「清理完成」、Build Cache 明顯下降、`df -h /` 的可用空間增加；最後跑健康檢查（`ops/host-ops.toml` 的 health）
- [ ] 3.3 [OPS:post][host-ops] api-production：在 `deploy` 的 crontab 附加每週排程 `0 21 * * 6 sh /opt/littleduck-api/docker-prune.sh >> /opt/littleduck-api/maintenance/docker-prune.log 2>&1`（台灣時間週日 05:00），保留既有的備份行，`crontab -l` 確認兩行都在。首次排程在 2026-12-12 21:00 UTC，之後確認紀錄檔多一筆「清理完成」
- [ ] 3.4 [OPS:post][host-ops] api-production：套用 journald 上限。需要 sudo，維運 Agent（`deploy` 身分）做不到，由 user 手動執行，不派維運 Agent；完成後把 `journalctl --disk-usage` 結果交給主對話 — 手動：scp deploy/maintenance/journald-littleduck.conf <有 sudo 的帳號>@<主機>:/tmp/ && ssh -t <有 sudo 的帳號>@<主機> 'sudo install -D -m 644 /tmp/journald-littleduck.conf /etc/systemd/journald.conf.d/50-littleduck.conf && sudo systemctl restart systemd-journald && sudo journalctl --vacuum-size=200M && journalctl --disk-usage && rm /tmp/journald-littleduck.conf'

## Workflow follow-up

- 3.3 首次排程（2026-12-12 21:00 UTC）後，確認紀錄檔有新的一筆「清理完成」，結果記到 handoff.md「維運紀錄」。
- 磁碟用量主動告警、移除停用的 Drone 容器：另開 issue（design.md Non-Goals）。
