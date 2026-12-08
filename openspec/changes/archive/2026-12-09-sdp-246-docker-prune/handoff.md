<!-- handoff.md 範本：複製到 openspec/changes/<change-id>/handoff.md。「狀態」區塊就地改值、永遠反映最新進度；下方各角色紀錄只追加，不改前面的內容。 -->
# Handoff：sdp-246-docker-prune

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
- **下一步**：合併
- **暫停原因**：無
- **更新**：主對話 — 2026-12-09 01:03

## 維運紀錄

<!-- 只有 tasks.md 有 [OPS] 任務時才會用到，由主對話（/ship-issue 第 5.5、10.5 步）就地追加列；沒有維運任務就留空表。
  結果：已執行／手動完成／待手動／失敗。plan id 沒有（手動或未執行）時寫「—」。稽核紀錄以 ldops audit --run <plan id> 查。 -->

| 任務 | 角色 | 目標 | plan id | 結果 | 時間 |
|------|------|------|---------|------|------|

---

## architect（Hikaru）— 2026-12-09 00:41

- **做了什麼**：
  - 讀 SDP-246、SDP-212 歸檔提案與維運紀錄、`deploy/woodpecker/docker-compose.yml`、`.woodpecker/*.yaml`、`deploy/ci/backend-bundle.sh`、`docs/deployment-runbook.md`、`ops/host-ops.toml` 與寫入限制 hook。確認問題存在：repo 與主機都沒有任何 build cache 清理；CI 已自行刪除建置映像，累積的是 build cache。
  - 建立 proposal、`specs/host-disk-maintenance/spec.md`（新 capability）、design（資料流圖、兩張元件互動時序圖、執行驗證觀察點 4 項、變異測試目標）、`openapi.yaml`（`paths: {}`）、tasks（[BE] 4 項、[OPS:post] 4 項，無 [FE]、無 [OPS:pre]）。
  - 自行決定（design.md「已自行決定的事項」）：
    - 排程放 `deploy` crontab（SDP-212 已確認可用、主機 UTC），台灣時間週日 05:00（`0 21 * * 6`）；
    - journald 以設定上限 `SystemMaxUse=200M`，由 user 以 sudo 套用；
    - 不調整 `ops/host-ops.toml`、不移除 Drone 容器、磁碟告警只寫 `WARN`，後兩者另開 issue。
- **未完成**：待確認問題 Q1、Q2。
- **風險**：
  - 命中高風險樣式 `deploy/**`，整體為高風險，合併前要 user 回覆「合併」。
  - [BE] 任務寫在 `deploy/`、`docs/`；主 repo `CLAUDE.md` 的「後端子目錄」目前只有 `backend/`，不放寬時後端 Agent 會被寫入限制 hook 擋下（Q2）。
  - containerd image store 下，清理後實際釋放的空間可能少於 `docker system df` 顯示的數字；3.2 會比對 `df -h /` 前後差異。
  - 不是不相容的 schema 變更：沒有任何 model 或資料表變動。
- **API 契約變動**：無
- **退回**：無

## architect（Hikaru）— 2026-12-09 00:45（修訂：user 回覆 Q1、Q2）

- **做了什麼**：
  - Q1：user 接受 mygo_v2_anon 超過一週的 build cache 一起被清，照原提案安裝每週排程（任務 3.3 不變）。
  - Q2：user 同意比照 SDP-212，主對話在派後端 Agent 前把主 repo `CLAUDE.md` 的「後端子目錄」暫改為 `backend/、deploy/、docs/`，合併後還原。
  - design.md 新增「已確認的決策」表，Open Questions 改為無；Risks 的 mygo 項改為已確認；proposal.md「寫入範圍」「影響其他專案」與 tasks.md 開頭說明同步更新。任務內容與數量不變。
- **未完成**：無待確認問題。
- **風險**：同上一節；另外，合併後要記得還原主 repo `CLAUDE.md` 的「後端子目錄」。
- **API 契約變動**：無
- **退回**：無（依 user 回覆修訂，不是退回）

## backend（Yasumi）— 2026-12-09

- **做了什麼**：任務 1.1、1.2、2.1、2.2 全部完成。新增 `deploy/maintenance/docker-prune.sh`、`test-docker-prune.sh`（21 個案例，假 docker，最後一行 PASS）、`journald-littleduck.conf`；`deploy/ci/backend-bundle.sh` 帶入 docker-prune.sh；新增 `docs/disk-maintenance-runbook.md` 並更正 `docs/deployment-runbook.md`。`backend/` 的 Go 未動，`gofmt -l .` 無輸出、`go vet ./...` 通過。
- **與設計的差異**：design D5 寫「`PRUNE_DISK_WARN_PCT=0` 時輸出有 WARN」，但 D3／tasks 規定門檻須為 1–100，0 會被拒絕；測試改用 `=1` 驗證 WARN、`=0` 驗證被拒絕。
- **未完成**：無 [BE] 項；3.x 為 ops-post，合併後執行。
- **風險**：腳本測試未接 CI；合併後記得還原主 repo `CLAUDE.md` 的「後端子目錄」。
- **API 契約變動**：無（`openapi.yaml` 為 `paths: {}`，無需改動）。非不相容的 schema 變更。

## integrator（Teshima）— 檢查通過

- 後端（`backend/`）：`gofmt -l .` 無輸出；`go vet ./...` 通過；`go test ./...` 全部 ok。Go 程式碼未改動；無前端任務。
- migration：不適用（無 model 變動，非不相容 schema 變更）。
- 規格：`openspec validate sdp-246-docker-prune --strict` valid；`openspec validate --specs` 33 passed、0 failed。無 `spec-sync.yaml`，規格同步不適用；規格免同步聲明：無。
- 變異測試：略過（CLAUDE.md 未設定變異測試；目標為 docker-prune.sh 的設定檢查、失敗退出、取鎖）。
- 執行驗證（專案通用）：略過後端／前端服務啟動——本次不改 api／前端，且 `design.md` 明示不在本機跑真的清理；只跑本次專屬觀察點。
- 執行驗證（本次專屬，4 點全通過）：
  1. `sh deploy/maintenance/test-docker-prune.sh` 最後一行 PASS、exit=0
  2. `PRUNE_UNTIL=1h sh deploy/maintenance/docker-prune.sh` 輸出 ERROR 點名 `1h`，exit=1
  3. grep 禁用 prune 指令 matches=1（無符合）
  4. backend-bundle.sh production 產出 `bundle/docker-prune.sh` 與 `bundle/db-backup.sh`，跑完已刪 `bundle/`、`.image-ref`，worktree 乾淨
- 核對：tasks.md 1.1–2.2 全勾；3.1–3.4 為 `[OPS:post]` 待維運；runbook 的腳本用法與 PRUNE_* 名稱和腳本檔頭一致；`deployment-runbook.md` 已改指向新 runbook 並註明不要 `docker image prune -a`；後端 commit 未動前端；worktree 乾淨且與 origin 同步。
- 風險：命中高風險樣式 `deploy/**`，整體高風險，合併前需 user 回覆「合併」；腳本測試未接 CI；合併後要還原主 repo `CLAUDE.md` 的「後端子目錄」。

## 主對話 — PR 前審查第 1 輪 — 2026-12-09 00:49

- reviewer 審查模式：退回 0 條、PR 備註 1 條（BE：測試未驗證清理前後用量紀錄），詳見 review.md 第 1 輪。結果：通過。

## integrator（Teshima）— 收尾

- 重切前 SHA（OLD）：`4b9a3e7f1e8999101b5fce32d32906c7eb18b7a9`
- 重切起點（FROM）：`bc5908cf766ed581fb3098a9a5c6611ae3d87904`（merge-base）
- 重切後 commit：`b3bab46 feat(deploy): 新增 Docker 定期清理腳本與 journald 上限設定`、`89b3f7c docs: 新增磁碟維護 runbook 並更正部署手冊`
- tree 比對：`git diff OLD HEAD` 為空
- PR：https://github.com/StevenShih-0402/littleduck_website/pull/47
- 附進 PR 的 review.md 備註：1 條
- 風險：高風險（`deploy/**`），合併前需 user 回覆「合併」；腳本測試未接 CI；合併後有 `[OPS:post]` 3.1–3.4。
- **收尾 HEAD**：`89b3f7cacb0de33ea35c7784967c85b13f9b9419`

## 主對話 — PR 中檢查第 1 輪 — 2026-12-09 01:03

- CI 全綠；/code-review high 8 條、/security-review 無漏洞；Akafuku 評定退回 0、PR 備註 8（皆 BE），詳見 review.md。已留言到 PR #47。風險等級：高（deploy/**）。

## integrator（Teshima）— 歸檔

- PR 中檢查已通過、user 已回覆合併（高風險）。以 `openspec archive --yes` 歸檔並同步主規格（新增 `openspec/specs/host-disk-maintenance/`，5 條 ADDED）。
- `openspec validate --specs` 通過。
- 未完成：tasks 3.1–3.4（`[OPS:post]`）保留未勾選，合併後由主對話處理。
