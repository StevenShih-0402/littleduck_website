# Tasks：sdp-242-sponsor-frontend-polish

後端先做完（第 1 章），前端才開工（第 2～4 章）。做法見 design.md 的 D0～D6。

- 後端驗證指令在 `backend/` 執行；每項完成時至少跑 `gofmt -l .`（要沒有輸出）、`go vet ./...`、`go test ./...`。
- 前端驗證指令在 `frontend/` 執行；每項完成時至少跑 `npm run test:design`、`npm run lint`、`npm run typecheck`。

## 1. 後端：設定更新檢查贊助檔位金額

- [x] 1.1 [BE] `internal/service/setting_service.go` 的 `Update()`：在標題與社群連結檢查之後、`repo.Save` 之前，逐一檢查 `in.Sponsor.Tiers[i].Amt` 是否在 `PaymentAmountMin`～`PaymentAmountMax`（沿用 `payment_service.go` 的常數），不符時回 `apperror.BadRequest(fmt.Sprintf("第 %d 個金額按鈕：金額需為 %d～%d 元的整數", i+1, PaymentAmountMin, PaymentAmountMax))`；更新 `SettingService` 介面上 `Update` 的註解（基本驗證改為列出標題、社群連結、檔位金額）。在 `internal/service/setting_service_test.go` 新增表格測試：10、20000、空 `tiers` 通過且有寫入；9、20001、0、-1 回 400、訊息完全等於上述格式（含正確的第 N 個）、`repo.saved` 為 nil；三個檔位中只有第 3 個超界時訊息為「第 3 個」（design.md D0；變異測試目標：`backend/internal/service/setting_service.go` 的檔位檢查）。驗證：`gofmt -l .` 無輸出、`go vet ./...`、`go test ./...` 通過。 — Update() 新增檔位金額檢查與表格測試（service 全數通過）
- [x] 1.2 [BE] `internal/controller/setting_controller.go` 的 `Update` swag 註解 `@Failure 400` 說明改為「標題為空、社群連結網址格式不正確，或贊助檔位金額超出 10～20000」；在 `internal/controller/setting_controller_test.go` 補一個 service 回檔位 `BadRequest` 時回 400、body 的 `code` 為 `BAD_REQUEST` 且 `message` 原樣帶出的測試；以 `go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g cmd/server/main.go -o docs` 重新產生 `docs/`（design.md D0）。驗證：`git diff --stat -- docs/` 只有 `docs.go`、`swagger.json`、`swagger.yaml`，且內容差異只在 PUT `/api/v1/settings` 的 400 說明；`gofmt -l .` 無輸出、`go vet ./...`、`go test ./...` 通過。 — swag 註解、控制器 400 測試、docs/ 重新產生（僅 400 說明差異）
- [x] 1.3 [BE] 執行驗證預跑與定稿：在 worktree 根目錄以 `CLAUDE.md`「## 執行驗證」的後端啟動指令起服務，跑 design.md「執行驗證觀察點」第 1、4、5、6 項並得到預期結果，跑完以停止指令清掉（`down -v`）；對照實作就地定稿 `openapi.yaml`（400 說明與範例訊息須與實作逐字相同）；在 handoff.md 註明「無 schema 變更」。驗證：四個觀察點輸出符合預期；`go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...` 沒有新增弱點（本機工具鏈較舊時多報的標準庫弱點以 CI 為準）。 — 觀察點 1/4/5/6 皆符合（404、400 第 2 個、60、200）；openapi.yaml 與實作一致無需改；govulncheck 僅標準庫弱點（本機工具鏈較舊，非新增）

## 2. 前端：純函式與測試

- [x] 2.1 [FE] 新增 `lib/api-error.mjs`（`ApiError` 類別帶 `status`、`code`；`isNotFoundError(err)`）與 `lib/api-error.test.mjs`（404 為真；400、500、一般 `Error`、`TypeError`、`null` 為假；`instanceof Error` 為真、`message` 保留），並把 `lib/api.js` 的 `request()` 在 `!res.ok` 時改丟 `new ApiError(message, res.status, envelope?.code ?? null)`，`message` 的產生方式與 401 處理不變（design.md D1；變異測試目標：`frontend/lib/api-error.mjs`）。驗證：`npm run test:design`、`npm run lint`、`npm run typecheck` 通過。 — 新增 ApiError／isNotFoundError 與 3 支測試，request() 改丟 ApiError
- [x] 2.2 [FE] 在 `lib/sponsor.mjs` 新增 `pollOutcome`、`resultPageState`、`isBfcacheRestore`，並在 `lib/sponsor.test.mjs` 依 design.md D2 判斷表逐列各寫至少一個案例（含：無 `tradeNo`、`notFound` 優先於 `payment`、`paid`／`failed`／未知狀態、`pending`＋`exhausted` 為 `unknown`、`exhausted` 時 `queryFailed` 決定 `detail`、`loading`；`pollOutcome` 的 stop／retry；`isBfcacheRestore` 對 `{persisted:true}`、`{persisted:false}`、`undefined`）（design.md D2、D3；變異測試目標：`frontend/lib/sponsor.mjs` 的 `pollOutcome`、`resultPageState`）。驗證：`npm run test:design`、`npm run lint`、`npm run typecheck` 通過。 — 新增 pollOutcome、resultPageState、isBfcacheRestore 與依判斷表的測試（test:design 64 通過）
- [x] 2.3 [FE] 在 `lib/sponsor.mjs` 新增 `taipeiMonthPrefix`、`sponsorKpis`、`validateSponsorTiers`，並在 `lib/sponsor.test.mjs` 補測試：`taipeiMonthPrefix(new Date("2026-11-30T17:00:00Z"))` 為 `"2026 / 12"`、`new Date("2026-12-31T15:59:59Z")` 為 `"2026 / 12"`、`new Date("2026-12-31T16:00:00Z")` 為 `"2027 / 01"`；`sponsorKpis` 只計 `paid`（含沒有 `status` 的舊資料）、本月只計當月前綴（不同年同月不算）、`monthLabel` 為 `"12 月"`／`"1 月"`、空陣列時各值為 0 且 `latest` 為 null；`validateSponsorTiers` 對 10、20000 通過，對 9、20001、0、10.5、`NaN` 回傳正確的 `index`，`message` 逐字等於後端格式「第 N 個金額按鈕：金額需為 10～20000 元的整數」、非陣列回 `index: -1`（design.md D4、D5；變異測試目標：`frontend/lib/sponsor.mjs` 的 `taipeiMonthPrefix`、`sponsorKpis`、`validateSponsorTiers`）。驗證：`npm run test:design`、`npm run lint`、`npm run typecheck` 通過。 — 新增 taipeiMonthPrefix、sponsorKpis、validateSponsorTiers 與測試（test:design 70 通過）

## 3. 前端：元件改用純函式

- [x] 3.1 [FE] `components/front/sponsor-result-page.jsx`：新增 `notFound` 狀態，`catch` 時以 `isNotFoundError` 分流；以 `pollOutcome` 決定是否重查；渲染改為依 `resultPageState` 的 `view`／`detail`／`showHome`，刪掉原本「`view === "pending" && exhausted`」那段額外說明；既有文案不改字（design.md D2）。驗證：`npm run test:design`、`npm run lint`、`npm run typecheck`、`npm run build` 通過；`npm run build` 後以 `./node_modules/.bin/next start -p 3100` 啟動，跑 design.md「執行驗證觀察點」第 2、3 項，分別輸出 `missing-ok queries=1 unknown=0` 與 `paid-ok`，跑完停止服務。 — 結果頁改用 pollOutcome／resultPageState，404 即停；觀察點 2、3 通過
- [x] 3.2 [FE] `components/front/sponsor-fab.jsx`：加 `useEffect` 註冊／移除 `window` 的 `pageshow`，`isBfcacheRestore(event)` 為真時 `setSubmitting(false)`、`setErr("")`、`setTsToken(null)`、`setTsReset(n => n + 1)`；`open` 不變；更新檔頭或送出處的註解，說明 bfcache 還原時會重設（design.md D3）。驗證：`npm run test:design`、`npm run lint`、`npm run typecheck`、`npm run build` 通過。 — 新增 pageshow 監聽，bfcache 還原時重設送出中、錯誤與 Turnstile
- [x] 3.3 [FE] `components/admin/admin-sponsor.jsx`：以 `const [now] = React.useState(() => new Date())` 取得時間，KPI 改用 `sponsorKpis(allDons, now)`，「本月贊助」小字改為 `monthCount + " 筆 · " + monthLabel`；`save()` 在送出前呼叫 `validateSponsorTiers(sp.tiers)`，不通過時 `setErr(message)` 並返回、不呼叫 `updateSettings`；後端 400 的訊息沿用既有 `catch` 顯示；檔位金額輸入框加 `min="10" max="20000" step="1"`（design.md D4、D5）。驗證：`npm run test:design`、`npm run lint`、`npm run typecheck`、`npm run build` 通過。 — KPI 改用 sponsorKpis（台北時區當月），儲存前 validateSponsorTiers，金額輸入加 min／max／step
- [x] 3.4 [FE] `design-sync/manifest.json`：在 `project/v2/admin-shell.jsx` 的 `deviations` 追加 `admin-sponsor.jsx` 的 SDP-242 紀錄（本月改台北時區當月、儲存前檢查檔位金額），在 `project/v2/front-home.jsx` 的 `deviations` 追加 `sponsor-fab.jsx` 的 SDP-242 紀錄（bfcache 還原時重設送出中與 Turnstile），`since` 用實作日期，不改任何 `sha256`（design.md D6）。驗證：`npm run test:design` 通過（含 `scripts/design-sync.test.mjs`），`node -e "JSON.parse(require('fs').readFileSync('design-sync/manifest.json','utf8'))"` 無錯誤。 — manifest 追加兩筆 SDP-242 deviations（admin-sponsor、sponsor-fab），sha256 未動

## 4. 前端：整體檢查

- [x] 4.1 [FE] 跑完整前端檢查並確認既有 e2e 依賴的文字未改：`npm ci`、`npm run test:design`、`npm run lint`、`npm run typecheck`、`npm run build`、`npm audit --audit-level=high` 全部通過；`git diff origin/main -- frontend/components/front/sponsor-fab.jsx` 中沒有改到「贊助 NT$」「自訂金額（NT$）」「✕ 金額需為 10～20000 元的整數」等 `frontend/e2e/sponsor.spec.mjs` 用到的文字。在 handoff.md 記下 `test:design` 的通過數。 — npm ci、test:design（70 通過）、lint、typecheck、build、audit（high）全過；sponsor-fab 無改到 e2e 用到的文字

## 5. 維運

本次不需要維運任務：沒有新的環境變數、CI secret、CI 變數或 DNS 記錄；合併後由 Woodpecker CD 照常部署前後端。
