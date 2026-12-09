# Proposal：sdp-242-sponsor-frontend-polish

Linear：SDP-242（SDP-104 PR 備註中前端尚未處理的項目；2026-12-06 確認仍存在於 main，2026-12-09 架構分析再次確認）

## Why

SDP-104 串好綠界後，前端還留下五個會讓訪客或管理員看到錯誤畫面的問題：查不到交易時結果頁空等約 51 秒、輪詢用完時文案矛盾、從綠界按「上一頁」回來贊助視窗關不掉、後台「本月」統計寫死 `2026 / 07`、後台金額檔位可以存成前台無法使用的值。這些判斷目前寫在元件裡，沒有自動化測試。檔位問題後端也有缺口：`PUT /api/v1/settings` 不檢查檔位金額，繞過後台畫面直接呼叫 API 仍能存入無效檔位（user 於 2026-12-09 決定本次一併處理）。

## What Changes

### 後端

- **設定更新檢查贊助檔位金額**（問題 5）：`PUT /api/v1/settings` 在儲存前逐一檢查 `sponsor.tiers[].amt`，必須在 10～20000（含）之間，與建立付款的金額範圍共用 `PaymentAmountMin`／`PaymentAmountMax` 常數。任一檔位不符時回 400 `BAD_REQUEST`（沿用既有錯誤碼與 `{code, message}` 格式），訊息指出第幾個檔位，設定維持原狀。`tiers` 為空陣列時照常通過。
- 更新該端點的 swag 註解（400 說明加上檔位金額）並重新產生 `backend/docs/`。

### 前端

- **API client 錯誤帶狀態碼**：`frontend/lib/api.js` 的 `request()` 失敗時改丟 `ApiError`（`Error` 的子類別，多帶 `status` 與後端 envelope 的 `code`）。`message` 不變，既有呼叫端照常運作。
- **結果頁判斷抽成純函式**（`frontend/lib/sponsor.mjs`）：
  - 查詢回 404 時立即顯示「付款未完成」並停止輪詢（問題 1）；
  - 輪詢用完、狀態仍是 `pending` 時，只顯示「還在確認付款結果」那組標題與說明，不再同時出現「付款處理中…請稍候」（問題 2）；
  - `sponsor-result-page.jsx` 只負責取資料與依純函式的結果渲染。
- **bfcache 還原時重設贊助視窗**（問題 3）：`sponsor-fab.jsx` 監聽 `pageshow`，`event.persisted` 為真時把送出中狀態、錯誤訊息與 Turnstile token 重設，按鈕與遮罩恢復可用。
- **後台「本月」改為台北時區的當月**（問題 4）：KPI 計算抽成純函式，以 `Asia/Taipei` 的當月 `yyyy / MM` 篩選已付款紀錄，卡片小字顯示實際月份（例：`12 月`）。
- **後台儲存檔位前檢查金額**（問題 5）：每個檔位金額都要通過既有的 `validateSponsorAmount`（10～20000 的整數）；不通過時不送出，並指出是第幾個檔位。錯誤訊息與後端相同。
- **測試**（問題 6）：上述純函式由 `npm run test:design`（`node --test lib/*.test.mjs`）涵蓋。元件層級的瀏覽器測試不在本次範圍（SDP-214 已建立 Playwright e2e）。
- 不新增功能開關（沒有新增前台可操作的功能，只修既有贊助流程）。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `payment-integration`：
  - 「前台贊助付款流程」補上三個情境：查無交易立即顯示未完成、輪詢用完只顯示一組「稍後確認」文案、從付款頁按上一頁返回時贊助視窗可再操作；
  - 「後台贊助統計只計入已付款」明定「本月」以台北時區的當月計算；
  - 新增「後台贊助檔位金額檢查」：後台畫面在儲存設定前，每個檔位金額必須在 10～20000 的整數範圍內。
- `site-settings-api`：新增「贊助檔位金額驗證」：設定更新端點對 `sponsor.tiers[].amt` 做範圍檢查，不符回 400 且設定不變。

## Impact

### 預計修改的檔案範圍（判斷能否與其他 issue 並行用）

| 端 | 路徑 | 變更 |
|----|------|------|
| 後端 | `backend/internal/service/setting_service.go` | `Update()` 加檔位金額檢查 |
| 後端 | `backend/internal/service/setting_service_test.go` | 補檔位金額的單元測試 |
| 後端 | `backend/internal/controller/setting_controller.go` | 只改 swag 註解的 400 說明 |
| 後端 | `backend/internal/controller/setting_controller_test.go` | 補檔位錯誤回 400 的 envelope 測試 |
| 後端 | `backend/docs/docs.go`、`swagger.json`、`swagger.yaml` | `swag init` 重新產生（只會改到 PUT `/api/v1/settings` 的 400 說明） |
| 前端 | `frontend/lib/api-error.mjs` | 新增：`ApiError` 類別與 `isNotFoundError()` |
| 前端 | `frontend/lib/api-error.test.mjs` | 新增：單元測試 |
| 前端 | `frontend/lib/api.js` | `request()` 失敗時改丟 `ApiError` |
| 前端 | `frontend/lib/sponsor.mjs` | 新增結果頁狀態、輪詢判斷、bfcache 判斷、台北當月、KPI、檔位檢查等純函式 |
| 前端 | `frontend/lib/sponsor.test.mjs` | 補上對應測試 |
| 前端 | `frontend/components/front/sponsor-result-page.jsx` | 改用純函式，處理 404 |
| 前端 | `frontend/components/front/sponsor-fab.jsx` | 監聽 `pageshow` 重設狀態 |
| 前端 | `frontend/components/admin/admin-sponsor.jsx` | KPI 改用純函式；儲存前檢查檔位 |
| 前端 | `frontend/design-sync/manifest.json` | `admin-sponsor.jsx`、`sponsor-fab.jsx` 各追加一筆 SDP-242 deviation |

- 會跟同時改 `setting_service.go`、`backend/docs/`（任何改 swag 註解的 issue）、`frontend/lib/api.js`、`frontend/lib/sponsor.mjs`、贊助元件或 `design-sync/manifest.json` 的 issue 衝突；其餘可並行。
- **API**：`PUT /api/v1/settings` 多一種 400 情況（檔位金額超出範圍）。狀態碼 400 與錯誤碼 `BAD_REQUEST` 都是既有的，規格本來就寫「無效設定內容回 400」，所以**不是破壞性變更**：不改路徑、欄位與成功回應，只把原本會被誤存的無效值擋下。`openapi.yaml` 記錄這個端點的 400 說明。前端沿用既有 `GET /api/v1/payments/{trade_no}` 的 404。
- **相容性注意**：若正式環境已存有超出範圍的檔位，之後任何 `PUT /api/v1/settings`（包含後台「網站設定」分頁只改標題）都會被 400 擋下，直到在「贊助管理」把檔位改正。錯誤訊息會指出第幾個檔位。seed 值（20、60、120）都在範圍內。
- **資料表**：無變動（不動 `backend/internal/model/`）。
- **相依套件**：無變動（swag 以 `go.mod` 既有的 v1.16.6 執行）。
- **功能開關**：不新增。贊助既有的 `sponsor`、`sponsor_payment` 開關行為不變。
- **風險等級**：沒有命中高風險檔案樣式（`setting_service.go`、`setting_controller.go` 不在金流、認證、資料表樣式內；`frontend/lib/api.js` 檔名不含 auth／token 等字樣，401 處理邏輯不動），也不是破壞性 API 變更，預期為「中」。
- **維運**：不需要。沒有新的環境變數、CI secret 或 DNS；合併後由 Woodpecker CD 照常部署前後端。
