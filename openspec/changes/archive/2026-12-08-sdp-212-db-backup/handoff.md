<!-- handoff.md 範本：複製到 openspec/changes/<change-id>/handoff.md。「狀態」區塊就地改值、永遠反映最新進度；下方各角色紀錄只追加，不改前面的內容。 -->
# Handoff：sdp-212-db-backup

## 狀態

<!-- 就地改值，不追加。中斷後重新派工時，開發 Agent 以這裡判斷從哪裡接續；不寫 commit SHA（以 git log --grep "wip(<ISSUE-ID>): <任務編號>" 對應）。
  階段由誰寫入：proposal（architect 建立；主對話提交提案時更新「最後完成」）→ backend（後端 Agent 開工）
  → frontend（後端 Agent 交棒，或沒有 [BE] 任務時前端 Agent 開工）→ integrating（最後一個開發 Agent 交接）→ reviewing（integrator 檢查通過；主對話做 PR 前審查）
  → ops-pre（選用：有 [OPS:pre] 任務時，主對話在 PR 前審查通過後執行維運；完成後改回 reviewing）
  → pr-checking（integrator 收尾重切並開 PR 後；主對話做 PR 中檢查）
  → awaiting-approval（只有高風險：主對話等待 user 回覆「合併」）→ archived（integrator 歸檔；之後由 integrator 合併）
  → ops-post（選用：合併後有 [OPS:post] 任務時，主對話執行維運與健康檢查；分支已合併，只寫在 worktree、不 commit）。
  integrator 檢查、PR 前審查、CI 或 PR 中檢查退回時改回被退回那一端的 backend／frontend（退回 architect 為 proposal）。
  合併隊列失敗不改階段，停下交給 user。 -->

- **階段**：archived <!-- proposal | backend | frontend | integrating | reviewing | ops-pre | pr-checking | awaiting-approval | archived | ops-post -->
- **最後完成**：integrator 歸檔
- **下一步**：合併（合併後執行 [OPS:post] 4.1–4.6）
- **暫停原因**：無
- **更新**：主對話 — 2026-12-08 21:37

## 維運紀錄

<!-- 只有 tasks.md 有 [OPS] 任務時才會用到，由主對話（/ship-issue 第 5.5、10.5 步）就地追加列；沒有維運任務就留空表。
  結果：已執行／手動完成／待手動／失敗。plan id 沒有（手動或未執行）時寫「—」。稽核紀錄以 ldops audit --run <plan id> 查。 -->

| 任務 | 角色 | 目標 | plan id | 結果 | 時間 |
|------|------|------|---------|------|------|

---

## architect（Hikaru）— 2026-12-06 00:00

- **做了什麼**：讀 SDP-212 與 compose、CD、部署包、runbook、`ops/host-ops.toml`，確認現況確實沒有 pg_dump 排程與還原流程。建立 proposal、`specs/db-backup/spec.md`（新 capability）、design（資料流圖、兩張元件互動時序圖、執行驗證觀察點 3 項、變異測試目標）、`openapi.yaml`（`paths: {}`）、tasks（[BE] 5 項、[OPS:post] 5 項，無 [FE]、無 [OPS:pre]）。
- **未完成**：Q1–Q4 待 user 決定；design.md 的 D3、D4、D5、D7 目前是「建議」，回覆後要修訂成定案。
- **風險**：
  - 命中高風險樣式 `deploy/**`，整體為高風險，合併前要 user 回覆「合併」。
  - [BE] 任務寫在 `deploy/`、`docs/`，依主 repo 暫時放寬的後端子目錄（SDP-213）；worktree 內 `CLAUDE.md` 仍是 `backend/`，派後端 Agent 前要確認寫入限制 hook 讀到放寬後的範圍。
  - 排程依賴 `deploy` 帳號能用 crontab（任務 4.2 先檢查），不能用時要退回 architect 改成 sidecar。
  - 不是不相容的 schema 變更：沒有任何 model 或資料表變動。
- **API 契約變動**：無
- **退回**：無

## architect（Hikaru）— 2026-12-06 23:06（修訂：user 回覆 Q1–Q4）

- **做了什麼**：
  - 依 user 的決定修訂 design.md 的 D3（age 非對稱加密，以 `alpine:3.21` 安裝 age 執行）、D4（Cloudflare R2＋rclone、`no_check_bucket`、bucket 不公開）、D5（本機 3 份、R2 14 份；每日台灣時間 04:00，主機為 UTC 時 cron 寫 `0 20 * * *`）、D7（演練在 user 本機做，新增 `--print-count-sql`），並加上「已確認的決策」表，Open Questions 改為無。
  - spec 補上：排程時間、Production 保留份數情境、主機上只有公鑰的要求與情境、演練在持有私鑰的本機執行。
  - proposal 同步更新。
  - tasks：
    - 1.1、2.1、3.2 補上 age、R2 細節；
    - 4.2 加時區與私鑰檢查；4.4 寫入實際的 cron 時間；
    - 原 4.5 拆成 4.5（host-ops 唯讀查 Production 筆數）與 4.6（user 本機手動演練，附手動指令）。
- **未完成**：無待確認問題。
- **風險**：
  - age 每次備份都要從 Alpine 套件庫安裝，主機暫時連不上套件庫時備份會失敗（以非零退出，不刪舊檔）。
  - 主機時區未知，4.2 會先記下，4.4 依結果換算。
- **API 契約變動**：無
- **退回**：無（依 user 回覆修訂，不是退回）

## backend（Yasumi）— 2026-12-06 23:50

- **做了什麼**：
  - `deploy/backup/db-backup.sh`、`backup.env.example`：容器名稱允許清單（先於任何 docker 指令）、flock、umask 077、pg_dump 管線進 age 加密（明文不落地）、`.partial` 改名、sha256、rclone 上傳並 `lsf` 確認、異地與本機輪替（只刪符合命名、保留最新、份數 < 1 視為設定錯誤、失敗不輪替）。
  - `deploy/backup/db-restore-drill.sh`：校驗、`--network none` 臨時 postgres:16、解密還原、各表筆數、`DRILL OK`、trap 清理、`--print-count-sql`。
  - `deploy/backup/test-db-backup.sh`：整合測試（真實 postgres、age、rclone 容器），最後一行 `PASS`。
  - `deploy/ci/backend-bundle.sh` 帶入 `db-backup.sh`；新增 `docs/db-backup-runbook.md`，`docs/deployment-runbook.md` 加兩處連結。
- **未完成**：無（[OPS:post] 4.1–4.6 依指示未執行）。
- **風險 / 實作決定**：
  - 校驗檔命名為 `<密文檔名>.sha256`（即 `littleduck-db-<ts>.dump.age.sha256`）；演練腳本要求它與密文同目錄。
  - `backup.env` 被 `sh` 直接載入，含空白的值要加引號；環境變數優先於 env 檔。`BACKUP_KEEP_*` 設為空字串視為設定錯誤。
  - 新增選用變數 `BACKUP_RCLONE_DOCKER_ARGS`（只供測試掛載本機路徑模擬異地），不影響 Production 設定。
  - rclone 容器以 `--user <deploy uid>:<gid>` 執行，並設 `HOME=/tmp`。
  - 演練臨時容器名為 `littleduck-restore-drill-<時間戳>-<pid>`。
  - 測試與演練需要 Docker 與網路（拉 postgres:16、alpine:3.21、rclone/rclone:1.68.2，並在容器內 apk 安裝 age）。
  - 尚未在真實 R2 驗證（rclone 以本機路徑 remote 模擬），首次驗證在 4.3。
- **API 契約變動**：無（`openapi.yaml` 維持 `paths: {}`，無需改動）。
- **schema**：無資料表變更，不涉及 AutoMigrate。
- **規格同步**：專案無 `openspec/spec-sync.yaml`。
- **驗證**：`sh deploy/backup/test-db-backup.sh` 最後一行 `PASS`（exit 0）；執行後 `docker ps -a` 中 `littleduck-(db-test|restore-drill)` 為 0；`backend/` 下 `gofmt -l .` 無輸出、`go vet ./...` 通過（未修改 Go 程式碼）。


## integrator（Teshima）— 檢查通過

- **後端（backend/）**：`gofmt -l .` 無輸出；`go vet ./...` 通過；`go test ./...` 全數 ok（未改 Go 程式碼，`git diff -- backend` 為空）。migration：無資料表變更，不適用。
- **規格**：`openspec validate sdp-212-db-backup --strict` valid；`openspec validate --specs` 30 passed。
- **變異測試**：略過（CLAUDE.md 未設定變異測試）。
- **執行驗證（專案通用）**：CLAUDE.md 的啟動流程為 api／前端服務，與本次無關（design.md 已說明），未執行；其觀察點略過。
- **執行驗證（本次專屬）**：
  1. `sh deploy/backup/test-db-backup.sh` → 最後一行 `PASS`，exit=0（通過）
  2. `BACKUP_DB_CONTAINER=mygo-db sh deploy/backup/db-backup.sh deploy/backup/backup.env.example` → 拒絕訊息點名 `mygo-db`，exit=1（通過）
  3. `docker ps -a | grep -c -E '^littleduck-(db-test|restore-drill)'` → `0`（通過）
  - 補充：任務 3.1 驗證（`backend-bundle.sh production` 產出 `bundle/db-backup.sh`）通過，並已清除 `bundle/`、`.image-ref`；`sh -n deploy/backup/*.sh` 通過；`deployment-runbook.md` 有 2 處 runbook 連結。無截圖觀察點。
- **核對**：[BE] 1.1–3.2 全勾；未勾選皆為 [OPS:post] 4.1–4.6（待維運）。worktree 乾淨、與 origin 一致。無 [FE]，越界檢查不適用；proposal.md 只有 `wip(SDP-212): 提案` commit。無 spec-sync.yaml。無規格免同步聲明。
- **風險**：命中 `deploy/**`，整體為高風險；尚未在真實 R2 驗證（以本機路徑 remote 模擬），首次驗證在 4.3；執行驗證需要 Docker 與網路。
- **退回**：無

## integrator（Teshima）— 收尾

- 重切前 SHA（OLD）：`c00bb1214413e9098354f289f0c2a41f4b62d60a`
- 重切起點（FROM）：`6afa1de7145b62cc8073ca64a2bc70ad94b12fe2`
- 重切後 commit：
  - `d94a675` feat(backup): 備份腳本、異地上傳輪替、還原演練與測試
  - `a264d29` feat(deploy): 部署包帶入備份腳本並新增 runbook
  - `e0a759f` docs(openspec): 提案、規格與交接紀錄
- tree 比對：`git diff OLD HEAD` 為空
- PR：https://github.com/StevenShih-0402/littleduck_website/pull/34
- 附進 PR 的 review.md 備註：5 條
- 風險：命中 `deploy/**`，高風險
- **收尾 HEAD**：`e0a759f520d850ad91471b77920538167253b2d5`

## 主對話 — 高風險審批：user 要求修改 — 2026-12-07

- **退回**：退回給後端（Yasumi），第 1 次。原因：高風險審批時 user 要求合併前先修 `review.md` 第 2 輪（PR 中）的 #1、#2：
  - #1 `docs/db-backup-runbook.md` 2.3 節沒有建立 `/opt/littleduck-api/backups/`，crontab 的 `>> backups/backup.log` 在腳本啟動前就因目錄不存在而失敗。
  - #2 `docs/db-backup-runbook.md` Production 還原的 `pg_restore --clean --if-exists --exit-on-error` 沒有 `--single-transaction`，中途失敗會留下已被 DROP 的表。

## 後端（Yasumi）— 退回第 1 次修正 — 2026-12-07

- #1 已修：runbook 2.3 節新增 `mkdir -p -m 700 /opt/littleduck-api/backups` 步驟與原因說明；tasks.md 4.2 的說明與手動指令同步建立 `backups/`（未勾選）。
- #2 已修：Production 還原的 `pg_restore` 加 `--single-transaction`，runbook 註明失敗時整批回滾。
- 驗證：`sh -n deploy/backup/*.sh` 通過、`sh deploy/backup/test-db-backup.sh` PASS。未動後端程式碼、未碰正式主機。

## integrator（Teshima）— 檢查通過（退回第 1 次修正後重檢）— 2026-12-07

- **後端（backend/）**：`gofmt -l .` 無輸出；`go vet ./...` 通過；`go test ./...` 全數 ok；`git diff` 對 backend 為空（未動 Go 程式碼）。migration 不適用。
- **規格**：`openspec validate sdp-212-db-backup --strict` valid；`openspec validate --specs` 30 passed。
- **變異測試**：略過（CLAUDE.md 未設定變異測試）。
- **執行驗證（專案通用）**：啟動流程為 api／前端服務，與本次無關（design.md 已說明），略過。
- **執行驗證（本次專屬）**：1. `sh deploy/backup/test-db-backup.sh` 最後一行 `PASS`、exit=0（通過）；2. `BACKUP_DB_CONTAINER=mygo-db sh deploy/backup/db-backup.sh deploy/backup/backup.env.example` 拒絕並點名 `mygo-db`、exit=1（通過）；3. 殘留容器計數 `0`（通過）。另 `sh -n deploy/backup/*.sh` 通過。無截圖觀察點。
- **修正核對**：增量 diff（298d320..HEAD）只動 `docs/db-backup-runbook.md`、`tasks.md` 4.2 說明、`handoff.md`。#1：runbook 2.3 加 `mkdir -p -m 700 /opt/littleduck-api/backups`，4.2 同步；#2：還原 `pg_restore` 加 `--single-transaction` 並註明整批回滾。兩項皆已確認。
- **核對**：未勾選皆為 [OPS:post] 4.1–4.6（待維運）。worktree 乾淨、與 origin 一致；越界檢查不適用；無 spec-sync.yaml；無規格免同步聲明。
- **風險**：命中 `deploy/**`，整體高風險；尚未在真實 R2 驗證（4.3 首次驗證）；執行驗證需要 Docker 與網路。review.md 第 2 輪 #3–#7 仍為 PR 備註。
- **退回**：無

## integrator（Teshima）— 收尾（高風險審批退回修正後）

- 重切前 SHA（OLD）：`db9b967f437770e53a9d4154462e1dc6537c0c39`
- 重切起點（FROM）：`e0a759f520d850ad91471b77920538167253b2d5`
- 重切後 commit：
  - `1531a15` fix(docs): 修正 db-backup runbook 缺建 backups 目錄與還原未加單一交易
  - `d985c6f` docs(openspec): 更新任務、交接與審查紀錄
- tree 比對：`git diff OLD HEAD` 為空
- PR：https://github.com/StevenShih-0402/littleduck_website/pull/34
- 附進 PR 的 review.md 備註：新增第 3 輪 1 條（共 6 條）
- 風險：命中 `deploy/**`，高風險；尚未在真實 R2／正式主機驗證
- **收尾 HEAD**：`d985c6fef863a51bc848473ca2a9e9dfcfa1c3cd`

## integrator — 歸檔（2026-12-08）

- 歸檔路徑：`openspec/changes/archive/2026-12-08-sdp-212-db-backup/`；新增主規格 `openspec/specs/db-backup/spec.md`（+6 requirements）。
- `openspec validate --specs`：31 passed, 0 failed。
- tasks.md 的 [OPS:post] 4.1–4.6 未勾選，屬合併後維運任務，不擋歸檔。
