# Proposal：sdp-243-sponsor-backend-polish

## Why

SDP-104 串接綠界後，PR 備註留下三個後端尾巴（SDP-243）：訪客進了綠界付款頁沒付款，贊助紀錄會永遠停在 `pending`；公開的付款狀態查詢接受任意編號，可查到舊的 seed 紀錄 `d1`～`d6` 的金額與狀態；綠界設定不完整時通知一律回 `0|CheckMacValue Error`，而且驗章用不到的 `ECPAY_RETURN_URL`、`ECPAY_CLIENT_BACK_URL` 沒填也會讓通知被拒，進行中的訂單因此卡在待付款。

## What Changes

- **待付款逾時**：新增付款狀態 `expired`。後端在啟動時與之後每小時把「建立超過 24 小時仍為 `pending`」的紀錄條件更新為 `expired`（只動 `pending`，不刪除紀錄）。逾時後若綠界補送付款成功通知，紀錄仍會轉為 `paid`；付款失敗通知不改變 `expired`。後台統計原本就只計 `paid`，不受影響。
- **狀態查詢範圍**：`GET /api/v1/payments/{trade_no}` 只接受符合本系統交易編號格式（`LD` 開頭、共 20 碼：`LD` + 12 位數字 + 6 碼大寫英數）的編號，其他一律回 404 `NOT_FOUND`，且不查資料庫。回應的 `status` 多一個可能值 `expired`。
- **通知的設定檢查**：`POST /api/v1/payments/ecpay/callback` 只要求 MerchantID、HashKey、HashIV 齊全即可驗章與處理；三者任一缺漏時回 `0|ECPay Config Missing`，不再回 `0|CheckMacValue Error`。`ReturnURL`、`ClientBackURL` 缺漏只影響建立付款（維持 503 `PAYMENT_UNAVAILABLE`）。
- 單元測試涵蓋以上三項；同步更新 swag 註解與 `backend/docs/`。
- 非破壞性：沒有路徑或欄位變動。`status` 新增列舉值 `expired`，既有前端把未知狀態當「付款未完成」（結果頁）或原樣顯示（後台標籤），不會壞掉。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `payment-integration`：新增「待付款逾時」需求；修改「後台贊助紀錄清單」（`status` 多 `expired`）、「綠界付款結果通知」（缺設定的回應字串、只要求三項驗章設定、逾時後補到的通知）、「查詢付款狀態」（編號格式限制、`expired`）。

## Impact

### 預計修改的檔案範圍（供並行判斷）

只動 `backend/`，`frontend/` 不動。

| 檔案 | 變動 |
|------|------|
| `backend/internal/model/donation.go` | 新增常數 `DonationStatusExpired`、更新 `Status` 欄位註解（不改欄位、不加索引，無 schema 變更） |
| `backend/internal/repository/donation_repository.go` | 新增 `ExpirePendingBefore(cutoff)` 條件更新 |
| `backend/internal/service/payment_service.go` | `Status()` 編號格式檢查；`HandleECPayCallback` 改用新的設定錯誤 |
| `backend/internal/service/payment_expiry.go`（新檔）、`payment_expiry_test.go`（新檔） | 待付款逾時的清理器與排程迴圈 |
| `backend/internal/service/payment_service_test.go` | 新增／調整測試與 fake repository |
| `backend/internal/service/payment/payment.go`、`ecpay.go`、`ecpay_test.go` | 新增 `ErrNotConfigured`；`VerifyCallback` 先檢查三項驗章設定 |
| `backend/internal/controller/payment_controller.go` | 只改 swag 註解（回應字串、404 條件） |
| `backend/cmd/server/main.go` | 啟動清理排程 |
| `backend/docs/`（`docs.go`、`swagger.json`、`swagger.yaml`） | `make swag` 重新產生 |

### 風險與相依

- 命中高風險檔案樣式：`backend/internal/model/**`、`backend/internal/service/payment/**`、`backend/internal/controller/payment_controller.go`，整體判定為**高風險**（合併前需 user 回覆「合併」）。
- 與其他動到上述檔案（尤其贊助／金流、`main.go`）的 issue 不宜並行。
- 不新增環境變數、CI secret、DNS；不需維運任務。部署走既有 Woodpecker CD。
- 前端無任務。後台贊助列表遇到 `expired` 會原樣顯示英文字 `expired`（`DON_STATUS` 沒有對應中文標籤），建議另開前端小 issue 補「已逾時」標籤；結果頁把 `expired` 視為「付款未完成」，行為正確。
