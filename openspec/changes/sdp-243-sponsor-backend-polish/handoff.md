<!-- handoff.md 範本：複製到 openspec/changes/<change-id>/handoff.md。「狀態」區塊就地改值、永遠反映最新進度；下方各角色紀錄只追加，不改前面的內容。 -->
# Handoff：sdp-243-sponsor-backend-polish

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
- **下一步**：風險審批（等待 user 回覆「合併」）
- **暫停原因**：高風險，等待 user 回覆合併
- **更新**：主對話 — 2026-12-09 PR 中檢查第 1 輪通過，等待高風險審批

## 維運紀錄

<!-- 只有 tasks.md 有 [OPS] 任務時才會用到，由主對話（/ship-issue 第 5.5、10.5 步）就地追加列；沒有維運任務就留空表。
  結果：已執行／手動完成／待手動／失敗。plan id 沒有（手動或未執行）時寫「—」。稽核紀錄以 ldops audit --run <plan id> 查。 -->

| 任務 | 角色 | 目標 | plan id | 結果 | 時間 |
|------|------|------|---------|------|------|

---

## architect（Hikaru）— 2026-12-09 09:44

- **做了什麼**：建立 proposal、delta spec（`payment-integration`：新增「待付款逾時」，修改「後台贊助紀錄清單」「綠界付款結果通知」「查詢付款狀態」）、design（資料流圖、狀態圖、前後端互動時序圖、8 個執行驗證觀察點、變異測試目標）、openapi.yaml 草稿、tasks（10 項 [BE]，無 [FE]、無 [OPS]）。
- **未完成**：無。
- **風險**：命中高風險檔案樣式（`backend/internal/model/**`、`backend/internal/service/payment/**`、`payment_controller.go`），整體高風險，合併前需 user 回覆「合併」。待付款時限採建議值 24 小時（理由見 design.md 決策 2）。後台會把 `expired` 原樣顯示為英文，建議另開前端 issue 補中文標籤。
- **API 契約變動**：無路徑或欄位變動。`GET /api/v1/payments/{trade_no}` 格式不符回 404；`status` 新增 `expired`（payments 與 donations）；callback 新增回應字串 `0|ECPay Config Missing`。非破壞性。
- **退回**：無

---

## backend（Yasumi）— 2026-12-09

- **做了什麼**：全部 10 項 [BE] 完成。新增 `expired` 狀態與 `ExpirePendingBefore`；`PaymentExpirer`（24 小時時限、每小時一次，main 以 goroutine 啟動）；`VerifyCallback` 只檢查 MerchantID／HashKey／HashIV，缺漏回 `ErrNotConfigured`，callback 對應 `0|ECPay Config Missing`，不再依賴 `Configured()`；`Status()` 先驗編號格式、不符 404 且不查 DB。
- **測試**：`go test ./...` 全通過、`gofmt -l .` 無輸出、`go vet ./...` 通過；`-race` 跑過 expirer 測試。另修正 `internal/router/router_test.go` 的路由掛載測試（原用 `NOPE` 判斷路由存在，格式檢查後必回 404，改用格式合法的編號）。
- **schema**：無 schema 變更（只新增 status 值 `expired`，欄位定義、索引不變；AutoMigrate 無須動作），相容既有資料庫。
- **openapi.yaml**：草稿與實作一致，無欄位修改；`backend/docs/` 已用 `make swag` 重新產生（只有描述與 status 註解文字變動）。
- **風險**：命中高風險檔案樣式（model、payment、payment_controller），需 user 回覆「合併」。後台 `expired` 會原樣顯示英文，建議另開前端 issue。
- **退回**：無

---

## integrator（Teshima）— 檢查通過

- **後端（backend/）**：`go test -count=1 ./...` 全部 ok；`gofmt -l .` 無輸出；`go vet ./...` 通過。型別檢查不適用。
- **migration**：無 schema 變更（只新增 status 值 `expired`）；執行驗證中在既有資料庫上重啟 api 成功。
- **規格**：`openspec validate sdp-243-sponsor-backend-polish --strict` 有效；`openspec validate --specs` 34 passed。無 `spec-sync.yaml`，規格同步不適用。
- **核對**：tasks 全勾、無 [OPS]；worktree 乾淨且與 origin 一致；後端 commit 未動前端；proposal 僅有「提案」commit。
- **變異測試**：略過（CLAUDE.md 未設定變異測試）。
- **執行驗證（專案通用）**：health 為 ok／up；`/api/v1/articles` 200；`localhost:3100/blog/a1` 200（npm ci 與 npm run build 成功）。
- **執行驗證（本次專屬）**：1 `d1`→404；2 `NOT_FOUND`；3 格式正確但不存在→404；4 `INSERT 0 2`；5 重啟後 health 就緒；6 `expired`；7 `pending`；8 `0|CheckMacValue Error`。8 項皆通過；無截圖觀察點。服務已停止，無殘留。
- **規格免同步聲明**：無
- **風險**：命中高風險檔案樣式（model、payment、payment_controller），需 user 回覆「合併」。未跑 govulncheck、npm audit（CI 負責）。
- **退回**：無

## integrator（Teshima）— 收尾

- 重切前 SHA `OLD`：`9c20450070aa44ec295684e55e884c6b7d120788`
- 重切起點 `FROM`：`a1966a5586fc56c21b8d7051beabb706cd836059`（merge-base，尚無 PR）
- 重切後 commit：
  - `b096ce4` feat(backend): 待付款逾時自動轉為 expired
  - `7c3b9f2` fix(backend): 付款 callback 驗章設定檢查與 Status 編號格式驗證
  - `1fb76c9` docs(backend): 更新 swagger 文件
  - `fa4ac25` docs(openspec): 提案、規格、交接與審查紀錄
- tree 比對：`git diff OLD HEAD` 為空
- PR：https://github.com/StevenShih-0402/littleduck_website/pull/48
- 附進 PR 的 review.md 備註：2 條
- 風險：repository SQL 條件僅 mock 測試（見 PR 備註 1）

**收尾 HEAD**：`fa4ac2559edc37e53cad4b269d588857c3ff2007`
