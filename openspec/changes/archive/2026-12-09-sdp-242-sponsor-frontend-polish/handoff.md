<!-- handoff.md 範本：複製到 openspec/changes/<change-id>/handoff.md。「狀態」區塊就地改值、永遠反映最新進度；下方各角色紀錄只追加，不改前面的內容。 -->
# Handoff：sdp-242-sponsor-frontend-polish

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
- **更新**：integrator — 2026-12-09

## 維運紀錄

<!-- 只有 tasks.md 有 [OPS] 任務時才會用到，由主對話（/ship-issue 第 5.5、10.5 步）就地追加列；沒有維運任務就留空表。
  結果：已執行／手動完成／待手動／失敗。plan id 沒有（手動或未執行）時寫「—」。稽核紀錄以 ldops audit --run <plan id> 查。 -->

| 任務 | 角色 | 目標 | plan id | 結果 | 時間 |
|------|------|------|---------|------|------|

---

## architect（Hikaru）— 2026-12-09

- **做了什麼**：讀 SDP-242（含 Agent notes）與 SDP-104 的程式碼現況，確認問題 1～6 都存在於 main（a1966a5）。建立 proposal、design（兩張資料流圖、一張時序圖、執行驗證觀察點 3 項、變異測試目標）、`payment-integration` 規格 delta（修改 2 條 requirement、新增 1 條）、`openapi.yaml`（`paths: {}`）、tasks（`[FE]` 8 項，無 `[BE]`、無 `[OPS]`）。
- **未完成**：無。
- **風險**：
  - `lib/api.js` 的 `request()` 改丟 `ApiError`（`Error` 子類別），所有 API 呼叫都經過這裡；呼叫端只讀 `e.message`，相容。
  - 執行驗證觀察點 2、3 以 Playwright 攔截 API 回應，依賴 SDP-214 已安裝的 Chromium。
  - 預期風險等級「中」（只動前端執行期程式碼，未命中高風險檔案樣式）。
- **API 契約變動**：無。
- **退回**：無。
- **待確認問題**：
  1. 後端 `PUT /api/v1/settings` 目前不檢查 `sponsor.tiers[].amt`，直接呼叫 API 仍可存入超出 10～20000 的檔位。是否在本 issue 一併補後端檢查（回 400）？選項：(a) 不做，另開 issue（建議；issue 範圍是前端，本次前端已擋住正常操作路徑）；(b) 本次加做，會新增 `[BE]` 任務並改動 settings service 與測試，`repos` 變為 backend, frontend。提案目前依 (a) 撰寫。

## architect（Hikaru）提案修訂 — 2026-12-09

- **做了什麼**：user 對待確認問題 1 選 (b)：本次一起做後端檢查。修訂內容：
  - `.linear.md` 的 `repos` 改為 `backend, frontend`；
  - proposal：新增「後端」段落與檔案範圍（`setting_service.go`、`setting_controller.go` 只改 swag 註解、兩份測試、`backend/docs/` 重新產生），補相容性注意；
  - 規格 delta：新增 `site-settings-api` 的「贊助檔位金額驗證」requirement（4 個情境）；`payment-integration` 的後台檔位檢查註明後端另有檢查；
  - design：新增 D0（後端檢查、錯誤格式沿用 `BAD_REQUEST`、與前端訊息逐字相同）、資料流圖加上後端檢查、新增後台儲存的前後端時序圖、執行驗證觀察點由 3 項增為 6 項（第 4～6 項以 JWT curl 驗證超界被拒、設定未變、上限可存）、變異測試目標加上 `setting_service.go`；
  - `openapi.yaml`：由 `paths: {}` 改為記錄 `PUT /api/v1/settings`（400 說明與範例）；
  - tasks：新增第 1 章 `[BE]` 3 項，前端章節順延為 2～4 章（`[FE]` 仍 8 項）。
- **未完成**：無。
- **風險**：
  - 不是破壞性 API 變更：400／`BAD_REQUEST` 是既有狀態碼與錯誤碼，路徑與成功回應不變。
  - 沒有命中高風險檔案樣式（不動 `backend/internal/model/`、金流、認證、middleware）。預期風險等級仍為「中」。
  - 正式環境若已存有超出範圍的檔位，部署後任何設定更新都會被 400 擋下，直到在「贊助管理」改正（訊息會指出第幾個檔位）。
- **API 契約變動**：`PUT /api/v1/settings` 新增一種 400 情況（檔位金額超出 10～20000），訊息「第 N 個金額按鈕：金額需為 10～20000 元的整數」。
- **退回**：無（屬 user 決定造成的修訂，不計入退回次數）。
- **待確認問題**：無。

## backend（Yasumi）— 2026-12-09

- **做了什麼**：1.1 `setting_service.go` `Update()` 新增檔位金額檢查（10～20000，訊息「第 N 個金額按鈕：金額需為 10～20000 元的整數」）與表格測試；1.2 swag 註解更新、控制器 400 測試、`backend/docs/` 重新產生（僅 PUT /settings 400 說明）；1.3 執行驗證觀察點 1/4/5/6 全部符合預期（404／400 含「第 2 個」／60／200），已 `down -v` 清除。
- **測試**：`gofmt -l .` 無輸出、`go vet ./...`、`go test ./...` 全過；govulncheck 只報本機工具鏈的標準庫弱點（非新增）。
- **未完成**：無。
- **風險**：正式環境若已有超界檔位，更新設定會被 400，需在贊助管理改正。
- **API 契約變動**：`openapi.yaml` 與實作一致，無需修改；無 schema 變更（無 model／AutoMigrate 變動）。
- **退回**：無。

## frontend（Fujimori）— 2026-12-09

- **做了什麼**：2.1 `lib/api-error.mjs`（`ApiError`、`isNotFoundError`）並讓 `request()` 丟 `ApiError`；2.2 `pollOutcome`、`resultPageState`、`isBfcacheRestore`；2.3 `taipeiMonthPrefix`、`sponsorKpis`、`validateSponsorTiers`；3.1 結果頁 404 即停、依 `resultPageState` 渲染、刪掉重複說明；3.2 `sponsor-fab` 監聽 `pageshow` 重設送出中／錯誤／Turnstile；3.3 後台 KPI 改台北時區當月、儲存前檢查檔位金額、輸入框加 min／max／step；3.4 manifest 追加兩筆 SDP-242 deviations（未動 sha256）；4.1 整體檢查。
- **檢查**：`npm ci`、`npm run test:design`（70 通過、0 失敗）、`npm run lint`（0 error，9 個既有 `<img>` warning）、`npm run typecheck`、`npm run build`、`npm audit --audit-level=high`（退出碼 0，僅 7 個 moderate）皆通過。
- **執行驗證觀察點 2、3**：`missing-ok queries=1 unknown=0`、`paid-ok`。本機 8080 埠已被其他程式佔用（後端無法綁定，且該服務對 3100 來源回 CORS 錯誤），前台因讀不到初始資料顯示「無法載入網站內容」，所以我在 Playwright 腳本中另外攔截所有 `**/api/v1/**` 回空資料，再讓 payments 路由套用 design.md 指定的 404／paid 回應。觀察點 1、4～6 由後端已跑過。Teshima 在 8080 空閒（或設定 `API_BASE_URL`）時照 design.md 原指令應可直接通過。
- **未完成**：無。仍依賴 mock 的部分：無。
- **風險**：`request()` 改丟 `ApiError`（繼承 `Error`，呼叫端只讀 `message`，相容）。後台問題 3、4、5 的畫面沒有執行觀察點，由單元測試涵蓋。
- **API 契約變動**：無。
- **退回**：無。

## integrator（Teshima）— 檢查通過

- **後端**（`backend/`）：`gofmt -l .` 無輸出；`go vet ./...` 通過；`go test ./...` 全過（service、controller 另以 `-count=1` 重跑通過）；govulncheck 僅報標準庫弱點與未呼叫的依賴弱點（本機工具鏈較舊，依 CLAUDE.md 以 CI 為準）。migration：無 model／AutoMigrate 變動，無 schema 變更。
- **前端**（`frontend/`）：`npm ci`；`npm run test:design` 70 通過 0 失敗；`npm run lint` 0 error（9 個既有 `<img>` warning）；`npm run typecheck` 通過；`npm run build` 通過；`npm audit --audit-level=high` exit 0。
- **規格**：`openspec validate sdp-242-sponsor-frontend-polish --strict` valid；`openspec validate --specs` 34 passed 0 failed。
- **變異測試**：略過（CLAUDE.md 未設定變異測試）。目標清單（sponsor.mjs、api-error.mjs、setting_service.go）未跑。
- **執行驗證（專案通用）**：`/health` 回 `{"status":"ok","database":"up"}`；`/api/v1/articles` 200；`localhost:3100/blog/a1` 200。皆通過。
- **執行驗證（本次專屬 design.md）**：
  1. payments 不存在 → 404：通過。
  2. 結果頁 404 即停：`missing-ok queries=1 unknown=0`，通過。
  3. 已付款畫面：`paid-ok`，通過。
  4. 檔位 5 被拒：`BAD_REQUEST`「第 2 個金額按鈕：金額需為 10～20000 元的整數」400，通過。
  5. 被拒後設定未變：60，通過。
  6. 上限 20000 可存：200，通過。
  - 無截圖觀察點。
- **執行驗證的環境偏離**：本機 8080 埠被其他程式佔用（`ss` 可見 127.0.0.1:8080 在監聽，對 Origin 3100 回 403）。依 CLAUDE.md 原指令啟動前端（未設 `API_BASE_URL`）時，前台打向 8080 取不到初始資料，觀察點 2、3 的 Playwright 在 5 秒內等不到文字而逾時。改以 `API_BASE_URL=http://localhost:18080 ./node_modules/.bin/next start -p 3100` 啟動前端（`/runtime-config.js` 注入 apiBaseUrl 指向 18080），其餘指令逐字照 design.md，觀察點 2、3 通過。這是環境衝突，不是產品問題；未使用 API 攔截以外的任何替代，payments 路由仍依 design.md 以 Playwright 攔截。服務已全數停止（`down -v`、next 已 kill，18080／3100 無殘留）。
- **核對**：tasks.md 無未勾選項目、無 `[OPS]` 任務；`openapi.yaml` 與 `PUT /api/v1/settings` 400 行為一致（觀察點 4 實測訊息相符）；`BE` commit（1.1、1.2）只動 backend/，`FE` commit 只動 frontend/，1.3、前端交接與提案 commit 無越界；`proposal.md` 只有 `wip(SDP-242): 提案` 一筆；`sponsor-fab.jsx` 未改動 e2e 依賴文字；manifest 只新增 12 行（deviations），未動 sha256；無 `spec-sync.yaml`，規格同步不適用；worktree 乾淨且與 origin 一致；非破壞性 API 變更。
- **規格免同步聲明**：無。
- **待維運**：無。
- **風險**：正式環境若已存有超界檔位，部署後更新設定會被 400，需先在贊助管理改正；後台畫面（KPI、儲存前檢查）無執行觀察點，只由單元測試涵蓋。
- **退回**：無。

## integrator（Teshima）— 收尾

- 重切前 SHA（OLD）：`d54e34796c745fd96be13f29e32655b4cb1c9dfc`
- 重切起點（FROM）：`a1966a5586fc56c21b8d7051beabb706cd836059`（merge-base）
- 重切後 commit：
  - `4f1b941 fix(api): 設定更新時檢查贊助檔位金額並補上 OpenSpec 變更`
  - `a75e00f fix(web): 修正贊助結果頁、bfcache 與後台 KPI 檔位檢查`
- tree 比對：`git diff OLD HEAD` 為空
- PR：https://github.com/StevenShih-0402/littleduck_website/pull/49
- 附進 PR 的 review.md 備註：0 條
- 風險：無新增
- **收尾 HEAD**：`a75e00f2846795d1bead9e1ec794b801c72067ee`

## integrator（Teshima）— 歸檔

- 歸檔路徑：`openspec/changes/archive/2026-12-09-sdp-242-sponsor-frontend-polish/`
- 同步主規格：payment-integration（+1 / ~2）、site-settings-api（+1）
- `openspec validate --specs`：34 passed, 0 failed
- 階段改為 `archived`，下一步合併。
