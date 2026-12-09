<!-- handoff.md 範本：複製到 openspec/changes/<change-id>/handoff.md。「狀態」區塊就地改值、永遠反映最新進度；下方各角色紀錄只追加，不改前面的內容。 -->
# Handoff：sdp-254-staging-htpasswd-move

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

- **階段**：awaiting-approval <!-- proposal | backend | frontend | integrating | reviewing | ops-pre | pr-checking | awaiting-approval | archived | ops-post -->
- **最後完成**：PR 中檢查
- **下一步**：風險審批
- **暫停原因**：高風險，等待 user 回覆合併
- **更新**：主對話 — 2026-12-10

## 維運紀錄

<!-- 只有 tasks.md 有 [OPS] 任務時才會用到，由主對話（/ship-issue 第 5.5、10.5 步）就地追加列；沒有維運任務就留空表。
  結果：已執行／手動完成／待手動／失敗。plan id 沒有（手動或未執行）時寫「—」。稽核紀錄以 ldops audit --run <plan id> 查。 -->

| 任務 | 角色 | 目標 | plan id | 結果 | 時間 |
|------|------|------|---------|------|------|
| 3.1 | host-ops | api-staging（littleduck-host） | — | 手動完成 | 2026-12-10 |

---

## architect（Hikaru）— 2026-12-10 00:00

- **做了什麼**：建立變更目錄。內容：proposal、design（資料流圖 1 張、時序圖 2 張、執行驗證觀察點 3 項、變異測試目標「無」）、delta specs（`staging-access` ADDED 1 項需求、`edge-sites` MODIFIED 1 項需求）、`openapi.yaml`（`paths: {}`）、tasks（`[BE]` 7 項、`[OPS:pre]` 1 項、`[OPS:post]` 3 項、`[FE]` 0 項）。
- **未完成**：無。
- **風險**：
  - 命中高風險樣式 `deploy/**`，整體為高風險，PR 要等 user 回覆「合併」。
  - **3.1 `[OPS:pre]` 必須在合併前完成**：推到 main 會自動跑兩條 Staging CD，新路徑沒有檔案時 `install-sites.sh` 會中止部署。
  - 主機搬檔要 root，host-ops（`deploy`，沒有 sudo）做不到，3.1、3.3、3.4 都是 user 手動；3.2 可以交給 service-ops。
  - 後端 Agent 要注意：本次沒有 Go 程式碼，不跑 `go test`／`gofmt`；兩支測試腳本需要本機 Docker，`test-staging-auth.sh` 還需要網路（apk）。
- **API 契約變動**：無。
- **退回**：無。

---

## backend（Yasumi）— 2026-12-10

- **做了什麼**：1.1～1.5、2.1、2.2 完成。兩個 Staging 樣板、install-sites.sh 註解、test-install-sites.sh、test-staging-auth.sh 改用 `/etc/nginx/auth/littleduck-staging.htpasswd`；runbook 與 cicd.md 更新並新增「帳密檔搬移（SDP-254）」小節。
- **驗證**：`test-staging-auth.sh` ALL PASS（nginx -t 通過）；樣板退回舊路徑時「後端：帶帳密 /health → 200」FAIL，回歸測試有效；shellcheck 無輸出；`sh -n install-sites.sh` 無輸出。
- **未完成**：無。1.3 已補跑 `sh deploy/edge/test-install-sites.sh`，五行 PASS、ALL PASS、結束碼 0。
- **風險**：命中 `deploy/**`，高風險；`[OPS:pre]` 3.1 必須在合併前由 user 以 root 完成。
- **API 契約變動**：無（`openapi.yaml` 為 `paths: {}`，未改）。無 DB schema 變更。


---

## integrator（Teshima）— 檢查通過

- **後端（backend/，無程式碼變更，仍照跑）**：`go test ./...` 全 ok；`gofmt -l .` 無輸出；`go vet ./...` 無輸出；`govulncheck@v1.10.0` 回報 39 項標準庫弱點（本機 Go 工具鏈較舊，依 CLAUDE.md 以 CI 為準，本次未動 Go 程式碼）。
- **前端（frontend/，無變更，仍照跑）**：`npm ci`、`npm run test:design`（70 pass、0 fail）、`npm run lint`（0 error、9 既有 warning）、`npm run typecheck`、`npm run build` 通過；`npm audit --audit-level=high` 結束碼 0（僅 7 項 moderate）。
- **migration**：無資料表變更，不適用。
- **規格**：`openspec validate sdp-254-staging-htpasswd-move --strict` valid；`openspec validate --specs` 34 passed。無 `spec-sync.yaml`，規格同步不適用，無免同步聲明。
- **變異測試**：不適用（design.md 目標為「無」；CLAUDE.md 亦未設定）。
- **執行驗證，專案通用**：後端 `/health` -> `{"status":"ok","database":"up"}`；`/api/v1/articles` -> 200；前端 `/blog/a1` -> 200。已 down -v 與 kill，無殘留。
- **執行驗證，本次專屬**：
  1. `sh deploy/edge/test-staging-auth.sh`：含「nginx -t 通過」，ALL PASS，結束碼 0。
  2. `sh deploy/edge/test-install-sites.sh`：ALL PASS，結束碼 0；跑前跑後 mygo-v2 容器 ID 五個完全相同，未留下或動到容器。
  3. `grep -rn 'edge-sites/[^ ]*htpasswd' deploy/edge docs`：有 3 行命中，皆在 `docs/deployment-runbook.md` 的「帳密檔搬移（SDP-254）」小節（舊路徑說明、複製指令、刪舊檔），deploy/edge 與 cicd.md 無命中。與 tasks 2.1 驗證條件（舊路徑只出現在搬移小節）一致，觀察點字面預期「無輸出」略有出入，列為說明、不判失敗。
  4. 補充：`sh -n install-sites.sh` 無輸出；shellcheck v0.10.0 `-S warning` 無輸出。
- **截圖觀察點**：無。
- **核對**：tasks.md 無未勾選 `[BE]`；待維運 3.1（OPS:pre，合併前必做）、3.2、3.3、3.4（OPS:post）。commit 僅動 deploy/、docs/、變更目錄，無越界；proposal.md 僅「提案」commit。worktree 乾淨且與 origin 一致。
- **風險**：命中 `deploy/**`，高風險，需 user 回覆「合併」；3.1 必須在合併前由 user 以 root 手動完成。
- **退回**：無。

---

## integrator（Teshima）— 收尾

- **重切前 SHA（OLD）**：`bc725158860405d514a66871cb26b8d57affe4b0`
- **重切起點（FROM）**：`85388c2b5b7d3d6c655cc37d241e4038e65d14cd`（merge-base，尚無 PR）
- **重切後 commit**：
  - `5ac48be` improvement(deploy): Staging 帳密檔改用 /etc/nginx/auth 新路徑（SDP-254）
  - `ce42183` docs: 更新帳密檔路徑並新增搬移與回滾小節（SDP-254）
  - `ba27b0f` docs(openspec): SDP-254 提案、規格、任務與審查紀錄
- **tree 比對**：`git diff OLD HEAD` 為空。
- **檢查後變動**：檢查通過後只有 handoff.md、review.md，以及 tasks.md 的 3.1 維運行被勾選，不需重新檢查。
- **PR**：https://github.com/StevenShih-0402/littleduck_website/pull/50（附 review.md PR 備註 3 條：2 條成立、1 條不成立）
- **風險**：高（命中 `deploy/**`）；3.1 已完成，合併後要做 3.2～3.4。
- **收尾 HEAD**：`ba27b0f942d272472c1ee65b4e1028ee6ff9a2ac`
