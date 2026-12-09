# Tasks：sdp-243-sponsor-backend-polish

只有後端任務（`[BE]`），前端與維運皆無。驗證指令都在 worktree 的 `backend/` 執行；每項完成後另跑 `gofmt -l .`（要沒有輸出）與 `go vet ./...`。

## 1. 資料層

- [x] 1.1 [BE] `backend/internal/model/donation.go` 新增常數 `DonationStatusExpired = "expired"` 並更新 `Status` 欄位與檔頭註解（`pending / paid / failed / expired`）；不改欄位定義、不加索引（無 schema 變更）。驗證：`go build ./...` — 新增常數與註解
- [x] 1.2 [BE] `backend/internal/repository/donation_repository.go` 的 `DonationRepository` 新增 `ExpirePendingBefore(cutoff time.Time) (int64, error)`：只把 `status = 'pending' AND created_at < cutoff` 的列改為 `expired`，回傳影響列數；同步更新 `backend/internal/service/payment_service_test.go`（及其他實作此介面的 fake）。驗證：`go build ./... && go vet ./...` — repository 與 mock 已實作

## 2. 後端邏輯

- [x] 2.1 [BE] `backend/internal/service/payment/payment.go` 新增 sentinel `ErrNotConfigured`（MerchantID、HashKey、HashIV 任一缺漏）。驗證：`go build ./...` — 新增 ErrNotConfigured
- [x] 2.2 [BE] `backend/internal/service/payment/ecpay.go` 的 `VerifyCallback` 開頭檢查 MerchantID、HashKey、HashIV 皆非空，缺任一回 `ErrNotConfigured`；`ReturnURL`、`ClientBackURL` 為空時仍照常驗章。`ecpay_test.go` 補三項各自缺漏、只缺兩個網址仍可驗章通過的測試（變異測試目標：`backend/internal/service/payment/ecpay.go`）。驗證：`go test ./internal/service/payment/...` — VerifyCallback 檢查驗章設定並補 4 項測試
- [x] 2.3 [BE] `backend/internal/service/payment_service.go` 的 `HandleECPayCallback` 移除開頭的 `!s.provider.Configured()` 檢查，新增 `callbackConfigError = "0|ECPay Config Missing"`，在 `VerifyCallback` 錯誤分派中把 `payment.ErrNotConfigured` 對應到它。測試：缺驗章設定回 `0|ECPay Config Missing` 且紀錄不變；provider 回報 `Configured()==false` 但驗章通過時仍回 `1|OK` 並轉 `paid`；`expired` 紀錄收到成功通知轉 `paid`、收到失敗通知維持 `expired`（變異測試目標：`backend/internal/service/payment_service.go` 的設定錯誤分派）。驗證：`go test ./internal/service/ -run 'Callback'` — callback 缺驗章設定回 0|ECPay Config Missing
- [x] 2.4 [BE] `backend/internal/service/payment_service.go` 的 `Status()` 先以 `^LD[0-9]{12}[A-Z0-9]{6}$` 檢查編號，不符直接回 `apperror.NotFound("付款紀錄不存在")`、不呼叫 repository。測試：`d1`、小寫 `ld…`、19／21 碼、含非英數字元皆 404 且 fake repository 未被呼叫；格式正確但查無回 404；`expired` 紀錄回 200 與 `status: expired`；並調整既有使用非 LD 編號的測試資料（變異測試目標：`backend/internal/service/payment_service.go` 的編號格式檢查）。驗證：`go test ./internal/service/ -run 'Status'` — Status 檢查編號格式並補測試
- [x] 2.5 [BE] 新增 `backend/internal/service/payment_expiry.go`：`PaymentExpirer`（`NewPaymentExpirer(repo, logger)`，未匯出欄位 `now`、`ttl`、`interval`），常數 `PaymentPendingTTL = 24 * time.Hour`、`paymentExpiryInterval = time.Hour`；`ExpireStale()` 以 `now() - ttl` 呼叫 `ExpirePendingBefore`；`Run(ctx)` 先執行一次、之後每個 interval 執行，`ctx` 取消即返回，錯誤只記 zap `Warn` 不中止。新增 `payment_expiry_test.go`：cutoff 恰為 `now - 24h`、repository 錯誤時 `Run` 不 panic 且下一輪仍會呼叫、`ctx` 取消後返回（以短 interval 測試）（變異測試目標：`backend/internal/service/payment_expiry.go`）。驗證：`go test ./internal/service/ -run 'Expir'` — 新增 PaymentExpirer 與 4 項測試
- [x] 2.6 [BE] `backend/cmd/server/main.go` 在 seed 之後、`r.Run` 之前以 goroutine 啟動 `PaymentExpirer.Run`。驗證：`go build ./... && go vet ./...` — main 以 goroutine 啟動 PaymentExpirer

## 3. 文件與整體檢查

- [x] 3.1 [BE] 更新 `backend/internal/controller/payment_controller.go` 的 swag 註解（Status 的 404 條件含格式不符；callback 回應字串加 `0|ECPay Config Missing`），並以 `make swag` 重新產生 `backend/docs/`；就地定稿變更目錄的 `openapi.yaml`。驗證：`git diff --stat backend/docs` 有對應變動，且 `go build ./...` 通過 — 更新 swag 註解與 docs，openapi.yaml 與實作一致
- [x] 3.2 [BE] 跑完整後端檢查：`go test ./...`、`gofmt -l .`（無輸出）、`go vet ./...`；在 `handoff.md` 註明「無 schema 變更（只新增 status 值 expired）」。驗證：三項指令皆通過 — 全部檢查通過，handoff 已註明無 schema 變更
