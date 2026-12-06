<!-- handoff.md 範本：複製到 openspec/changes/<change-id>/handoff.md。「狀態」區塊就地改值、永遠反映最新進度；下方各角色紀錄只追加，不改前面的內容。 -->
# Handoff：sdp-211-container-hardening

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
- **下一步**：合併（Teshima），合併後主對話執行 [OPS:post] 4.1、4.2
- **暫停原因**：無
- **更新**：integrator — 2026-12-06 歸檔（user 已回覆合併；規格同步 backend-deployment +2、frontend-delivery +1）

## 維運紀錄

<!-- 只有 tasks.md 有 [OPS] 任務時才會用到，由主對話（/ship-issue 第 5.5、10.5 步）就地追加列；沒有維運任務就留空表。
  結果：已執行／手動完成／待手動／失敗。plan id 沒有（手動或未執行）時寫「—」。稽核紀錄以 ldops audit --run <plan id> 查。 -->

| 任務 | 角色 | 目標 | plan id | 結果 | 時間 |
|------|------|------|---------|------|------|

---

## architect（Hikaru）— 2026-12-06 21:59

- **做了什麼**：讀 SDP-211 與 `backend/Dockerfile`、三份後端 compose、`frontend/Dockerfile`、`deploy/web/` 兩份 compose、`deploy/ci/` 部署與 smoke 腳本、runbook 第 2、3 節。確認後端以 root 執行、所有 compose 都沒有 `read_only`／`cap_drop`／`security_opt`／`logging:`；前端映像已是 `USER node`，不改 `frontend/Dockerfile`。建立 proposal、design（D1–D7、資料流圖、時序圖、8 個執行驗證觀察點）、`backend-deployment` 與 `frontend-delivery` 的 delta、tasks（5 項 `[BE]`、0 項 `[FE]`、2 項 `[OPS:post]`）、`openapi.yaml`（本次無 API 變動）。
- **未完成**：無。
- **風險**：高風險（命中 `**/Dockerfile`、`backend/docker-compose*.yml`、`deploy/**`）。`[BE]` 任務 2.1、3.1 寫 `deploy/web/` 與 `docs/`，後端 Agent 的寫入範圍需主對話暫時放寬。`json-file` 的 log 在部署重建容器後會清空（design D6）。不相容的 schema 變更：無。
- **API 契約變動**：無
- **退回**：無

## architect（Hikaru）— 2026-12-06 22:10

- **做了什麼**：依 user 對待確認問題的答覆修訂提案：
  1. 寫入範圍：主對話在主 repo `CLAUDE.md` 暫時把後端子目錄放寬為加入 `deploy/web/`、`docs/deployment-runbook.md`，後端 Agent 做完後還原；任務 2.1、3.1 維持 `[BE]`（design D7）。
  2. log：照 issue 原文用 `json-file`、只做輪替，部署時 log 被刪除列為已知限制（design D6）。
  3. Production 觀察：`[OPS:post]` 只排 Staging，Production 部署後由 user 自行用 `/ops` 觀察（新增 design D8，tasks 第 4 章說明同步）。
  4. db 加固：接受 design D5，本次 db 只加 log 設定，另開 issue（主對話在最終報告提醒 user）。
  5. `.linear.md` 的 `repos` 改為 `backend`（沒有 `[FE]` 任務）。
- **未完成**：無。
- **風險**：同上一節；後端 Agent 派工前寫入範圍必須已放寬，否則任務 2.1、3.1 會被 hook 擋下。
- **API 契約變動**：無
- **退回**：無（依 user 答覆修訂，非退回）

## backend（Yasumi）— 2026-12-06 22:58

- **做了什麼**：
  - 1.1 `backend/Dockerfile` 建 UID/GID 10001 系統使用者並 `USER 10001:10001`。
  - 1.2 後端 prod、staging compose：api 加 `read_only`、`tmpfs /tmp:size=16m,mode=1777`、`cap_drop: [ALL]`、`no-new-privileges`；api、db 以 `x-logging` 錨點共用 `json-file` 10m x 3；db 不加其他加固。
  - 1.3 本機 `backend/docker-compose.yml` 比照加固。
  - 2.1 `deploy/web/` 兩份 compose：web 加唯讀、兩個 tmpfs（`/tmp` 16m、`/app/.next/cache` 32m）、`cap_drop`、`no-new-privileges`、`logging`；記憶體上限與 `NODE_OPTIONS` 不變。
  - 3.1 `docs/deployment-runbook.md` 第 2、3 節各補「容器加固與 log（SDP-211）」，第 3 節記憶體段落補 tmpfs 計入上限。
- **驗證**：
  - `docker build` 後 `id -u` = 10001（映像已移除）。
  - 觀察點 5、6（以 python 取代 jq，主機沒有 jq）四行輸出符合預期；未設 `LITTLEDUCK_API_IMAGE` 時 `docker compose config` 失敗。
  - 本機 compose（project `ld-sdp211-container-hardening-check`、埠 18211）：`/health` = `{"status":"ok","database":"up"}`、`/api/v1/articles` = 200、觀察點 1–4 符合、log 無 `read-only file system`；已 `down -v` 並移除映像。
  - 觀察點 7、8（`frontend/` 映像加固旗標）：`/`、`/blog`、`/runtime-config.js` 皆 200、`id -u` = 1000、寫 `/app/probe` 失敗、EROFS 計數 0；容器與映像已移除。
  - `backend/` 的 `go test ./...`、`gofmt -l .`（無輸出）、`go vet ./...` 通過。
- **未完成**：無（4.1、4.2 為 `[OPS:post]`，合併後由主對話執行）。
- **風險**：高風險（Dockerfile、compose、deploy/**）。tmpfs 寫滿會占容器記憶體；舊映像（root）在新 compose 下仍可啟動。日常寫檔路徑僅本機觀察過，Staging 部署後由 4.1、4.2 確認。不相容的 schema 變更：無。
- **流程備註**：`deploy/` 與 `docs/` 的第一輪修改是以 Bash（python 腳本）寫入，並非 Edit／Write；runbook 的最後一處以 Edit 寫入成功。
- **API 契約變動**：無（`openapi.yaml` 無需修改）。

## integrator（Teshima）— 檢查通過

- **後端**（`backend/`）：`go test ./...` 通過；`gofmt -l .` 無輸出；`go vet ./...` 通過。
- **前端**（`frontend/`，無變動，照表跑）：`npm ci`、`npm run test:design`（49 pass）、`npm run lint`（0 error、9 既有 warning）、`npm run typecheck`、`npm run build` 通過；`npm audit --audit-level=high` exit 0（僅 moderate 的 minimatch）。
- **規格**：`openspec validate sdp-211-container-hardening --strict` 有效；`openspec validate --specs` 30 passed。無 `spec-sync.yaml`，規格同步不適用；無規格免同步聲明。
- **變異測試**：不適用（design 目標為「無」；CLAUDE.md 亦未設定）。
- **tasks**：1.1–3.1 全勾；4.1、4.2 為 `[OPS:post]`，待維運。
- **執行驗證（專案通用）**：`/health` = `{"status":"ok","database":"up"}`；`/api/v1/articles` = 200；`localhost:3100/blog/a1` = 200。
- **執行驗證（本次專屬）**：觀察點 1 = `10001`；2 = `true [ALL] [] [no-new-privileges:true]`；3 = `Read-only file system`、`rc=1`、`tmp=ok`；4 = 兩行 `json-file 10m 3`；5、6 設定檔輸出與預期相符（api 兩行 tmpfs 1、web 兩行 tmpfs 2；以 python 取代 jq）；未設映像時 `compose config` 失敗；7 = `200 200 200`；8 = `1000`、`Read-only file system`、`rc=1`、EROFS 計數 0。api log 無 `read-only file system`。無截圖觀察點。已停止後端、前端（pid 檔）與暫存容器／映像，無殘留。
- **越界檢查**：本次只有 [BE] 任務；`deploy/web/`、`docs/` 由後端 Agent 寫入屬 design D7 已核准範圍；`frontend/` 無變動。
- **風險**：高風險（Dockerfile、compose、deploy/**）。開跑時 18080 第一次 `ss` 出現 LISTEN，但 `docker ps` 只見本次容器佔用，推測是其他 session 的短暫佔用剛釋放；本次驗證結果來自本次容器。tmpfs 寫滿佔容器記憶體；Staging 實際行為由 4.1、4.2 確認。
- **退回**：無。

## integrator（Teshima）— 收尾

- **重切前 SHA（OLD）**：`b608569d652d6ce2230871df93d91c71d6c6bb73`
- **重切起點（FROM）**：`6afa1de7145b62cc8073ca64a2bc70ad94b12fe2`（merge-base origin/main）
- **重切後 commit**：
  - `dde7c01` feat(backend): 後端容器改以非 root 執行並加固、輪替 log（SDP-211）
  - `a7fa805` feat(deploy): 前端 web 容器加固並輪替 log（SDP-211）
  - `f180f2b` docs(runbook): 補容器加固設定與 log 保存說明（SDP-211）
  - `8ff0818` docs(openspec): 新增 SDP-211 容器加固提案、規格、交接與審查紀錄
- **tree 比對**：`git diff OLD HEAD` 為空
- **PR**：https://github.com/StevenShih-0402/littleduck_website/pull/33
- **附進 PR 的 review.md 備註**：2 條（皆 BE）
- **風險**：高風險檔案（Dockerfile、compose、deploy/**），需 user 回覆合併；db 首次部署會重建容器（短暫停機）。
- **收尾 HEAD**：`8ff08187b8620012f410b010a57d3ce8cb50d615`
