# Design：sdp-243-sponsor-backend-polish

## Context

動機見 proposal.md「Why」。現況（以 `main` 程式碼為準）：

- `backend/internal/service/payment_service.go`：`Status()` 直接 `repo.FindByID(tradeNo)`；`HandleECPayCallback` 開頭 `!s.provider.Configured()` 就回 `callbackMacError`。
- `backend/internal/config/config.go`：`ECPayConfig.Configured()` 要求五項（MerchantID、HashKey、HashIV、ReturnURL、ClientBackURL）皆非空。`ECPayService.Configured()` 直接轉呼叫它；`CreatePayment` 也用它擋 503。
- `backend/internal/service/payment/ecpay.go`：`VerifyCallback` 只用 HashKey、HashIV、MerchantID。
- `backend/internal/model/donation.go`：`status` 只有 `pending`／`paid`／`failed`；`created_at` 由 GORM 自動填。
- `backend/internal/repository/donation_repository.go`：`MarkPaid` 條件為 `status <> 'paid'`、`MarkFailed` 條件為 `status = 'pending'`。
- 服務沒有任何背景排程；`cmd/server/main.go` 直接 `r.Run()` 阻塞。
- 前端：後台 `admin-sponsor.jsx` 的 KPI 只計 `paid`；未知狀態的標籤以原字串顯示。結果頁 `resultView()` 把未知狀態視為 `missing`（付款未完成）。

## Goals / Non-Goals

**Goals:**

- 待付款紀錄超過時限後標為 `expired`，綠界補送的成功通知仍能入帳。
- 狀態查詢只接受本系統產生的交易編號格式。
- 通知只依賴驗章所需的三項設定，缺設定時回可辨識的字串。

**Non-Goals:**

- 不刪除任何贊助紀錄，也不清理 `failed`／`expired`。
- 不做速率限制（SDP-190 已處理）。
- 不改前端（`expired` 的中文標籤建議另開 issue）。
- 不把逾時時限做成環境變數（見決策 2）。
- 不改 `ECPayConfig.Configured()` 對建立付款的語意（五項仍全部必要）。

## Decisions

### 1. 標為 `expired`，不刪除

| 方案 | 優點 | 缺點 |
|------|------|------|
| **新增 `expired` 狀態（採用）** | 保留稽核軌跡；逾時後綠界補送成功通知仍查得到紀錄，`MarkPaid`（`status <> 'paid'`）會照常入帳 | 列舉多一個值；後台標籤暫顯示英文 |
| 刪除（含軟刪除） | 資料表最乾淨 | 逾時後才完成付款時，通知回 `0|Order Not Found`，錢收了卻沒有紀錄 |
| 改成 `failed` | 前端不必改 | 語意錯誤（不是付款失敗，是沒付款），後台無法區分 |

`MarkFailed` 維持只改 `pending`，所以 `expired` 不會被失敗通知改成 `failed`；成功通知則會把 `expired` 轉成 `paid`。不需改既有兩個條件更新。

### 2. 時限 24 小時、每小時清理、啟動時先跑一次（建議值）

- **時限 24 小時**：本站只開信用卡（`ChoosePayment=Credit`），正常情況下訪客在付款頁幾分鐘內就會完成或放棄；綠界在通知未收到 `1|OK` 時會重送，重送會延續一段時間。取 24 小時遠大於付款頁停留與通知重送的時間，訪客「隔天回來看結果頁」仍會看到處理中而不是付款未完成的機會也很小。由於決策 1 讓逾時後的成功通知仍會入帳，時限設長或設短都不會造成漏帳，只影響「待付款」在後台停留多久，所以不需要精確。
- **每小時清理**：資料量極小（個人網站贊助），一次條件 UPDATE 成本可忽略；以小時為粒度，紀錄最晚在建立後 25 小時內轉為 `expired`。
- **啟動時先跑一次**：部署或重啟後不必等滿一小時。
- **常數而非環境變數**：避免新增部署設定與維運任務；需要調整時改常數即可。常數放在 `payment_expiry.go`：`PaymentPendingTTL = 24 * time.Hour`、`paymentExpiryInterval = time.Hour`。

### 3. 清理器設計

- Repository 新增 `ExpirePendingBefore(cutoff time.Time) (int64, error)`：`UPDATE donations SET status='expired', updated_at=now WHERE status='pending' AND created_at < cutoff AND deleted_at IS NULL`（以 GORM `Model(&Donation{}).Where(...).Update(...)` 實作，軟刪除條件由 GORM 自動加上）。回傳影響列數。
- Service 新增獨立型別 `PaymentExpirer`（新檔 `backend/internal/service/payment_expiry.go`），不擴充 `PaymentService` 介面（避免動到 router 的組裝與既有 fake）：
  - `ExpireStale() (int64, error)`：以注入的 `now()` 算出 `cutoff = now - TTL` 後呼叫 repository。
  - `Run(ctx context.Context)`：先呼叫一次 `ExpireStale`，之後依 ticker 每小時呼叫；`ctx` 取消即返回。錯誤以 zap 記 `Warn`，影響列數 > 0 時記 `Info`；絕不 panic、不 `Fatal`。
  - 建構子 `NewPaymentExpirer(repo, logger)`，`now`、`ttl`、`interval` 為未匯出欄位，測試可在同 package 內覆寫。
- `cmd/server/main.go` 在 seed 之後、`r.Run` 之前以 `go expirer.Run(ctx)` 啟動（`ctx` 用 `context.Background()` 即可，程序結束即停止）。
- 沒有加索引：資料表筆數極少，`status`／`created_at` 全表掃描成本可忽略；也因此不動 schema。

替代方案：在 PostgreSQL 用 `pg_cron` 或外部 cron 呼叫管理端點——需要額外部署設定，對單一容器的服務不划算。

### 4. 狀態查詢的編號格式

- 在 `payment_service.go` 以套件層級的 `regexp.MustCompile("^LD[0-9]{12}[A-Z0-9]{6}$")` 驗證，對齊 `newTradeNo`（`tradeNoPrefix` + `yyMMddHHmmss` + `tradeNoRandomLen` 碼 `tradeNoAlphabet`）。不符時直接回 `apperror.NotFound("付款紀錄不存在")`，不查資料庫（訊息與查無時相同，不透露差異）。
- 比 issue 的「`LD` 開頭、共 20 碼」更嚴格（中間 12 碼限數字），仍完全涵蓋本系統產生的所有編號。
- 選擇放 service 而非 controller／路由：規則屬業務邏輯，與編號產生邏輯放同一檔，且單元測試可直接打 service。

### 5. 通知只要求三項驗章設定

- `payment` 套件新增 `ErrNotConfigured`。`ECPayService.VerifyCallback` 一開頭檢查 `MerchantID`、`HashKey`、`HashIV` 皆非空，缺任一回 `ErrNotConfigured`（避免以空金鑰算出可預測的 CheckMacValue）。
- `HandleECPayCallback` 移除開頭的 `!s.provider.Configured()` 檢查，改在 `VerifyCallback` 的錯誤分派加上 `errors.Is(err, payment.ErrNotConfigured)` → 回 `callbackConfigError = "0|ECPay Config Missing"`。
- 不改 `PaymentProvider` 介面方法，只加一個 sentinel error；`ECPayConfig.Configured()`、`CreatePayment` 的 503 行為不變。
- 回應字串採英文、與既有 `0|MerchantID Error` 等風格一致；綠界收到非 `1|OK` 會重送，設定補齊後重送的通知即可入帳。

## 資料流圖

```mermaid
flowchart TD
    %% 宣告區
    subgraph Expiry["待付款逾時"]
        Tick(["啟動或每小時"])
        Cutoff("計算 now − 24h")
        ExpireUpdate("pending 且早於 cutoff 改 expired")
    end
    subgraph StatusQuery["狀態查詢"]
        StatusReq(["GET /payments/{trade_no}"])
        FormatOK{"符合 LD 格式？"}
        FindRecord("FindByID")
        Status404(["404 NOT_FOUND"])
        Status200(["200 trade_no amount status"])
    end
    subgraph Callback["綠界通知"]
        CallbackReq(["POST /payments/ecpay/callback"])
        KeysOK{"三項驗章設定齊全？"}
        ConfigMissing(["0 ECPay Config Missing"])
        VerifyMac("驗 CheckMacValue 與 MerchantID")
        ApplyResult("MarkPaid 或 MarkFailed")
        CallbackOK(["1 OK"])
    end
    Donations[("donations")]

    %% 連線區
    Tick ==> Cutoff ==> ExpireUpdate
    ExpireUpdate ==> Donations
    StatusReq ==> FormatOK
    FormatOK -- "否" --> Status404
    FormatOK == "是" ==> FindRecord
    FindRecord -.-> Donations
    FindRecord -- "查無" --> Status404
    FindRecord == "找到" ==> Status200
    CallbackReq ==> KeysOK
    KeysOK -- "否" --> ConfigMissing
    KeysOK == "是" ==> VerifyMac
    VerifyMac ==> ApplyResult
    ApplyResult ==> Donations
    ApplyResult ==> CallbackOK
```

- 驗章失敗、查無交易、金額不符等既有分支未變，圖中省略（見 `openspec/specs/payment-integration/spec.md`）。
- `MarkPaid` 條件 `status <> 'paid'`：`pending`、`failed`、`expired` 都可轉 `paid`；`MarkFailed` 條件 `status = 'pending'`。
- 依據：`backend/internal/service/payment_service.go`、`backend/internal/service/payment/ecpay.go`、`backend/internal/repository/donation_repository.go`。

## 狀態轉換

```mermaid
stateDiagram-v2
    state "pending" as Pending
    state "paid" as Paid
    state "failed" as Failed
    state "expired" as Expired

    [*] --> Pending: 建立付款
    Pending --> Paid: 成功通知
    Pending --> Failed: 失敗通知
    Pending --> Expired: 建立逾 24 小時
    Failed --> Paid: 成功通知
    Expired --> Paid: 逾時後補到成功通知
```

- `expired` 收到失敗通知維持 `expired`；`paid` 不會轉出。
- 依據：`backend/internal/repository/donation_repository.go`（`MarkPaid`、`MarkFailed`、新增的 `ExpirePendingBefore`）。

## 前後端互動時序圖

```mermaid
sequenceDiagram
    participant Browser as 前台結果頁
    participant API as 後端 API
    participant ECPay as 綠界
    participant Job as 逾時清理
    participant DB as donations

    Browser->>API: GET 付款狀態
    alt 編號不符 LD 格式
        API-->>Browser: 404 NOT_FOUND
    else 格式正確
        API->>DB: FindByID
        DB-->>API: 紀錄或查無
        API-->>Browser: 200 status 或 404
    end
    Note over Browser: pending 時依既有節奏重查；expired 視為付款未完成

    Job->>DB: pending 且建立逾 24h 改 expired
    ECPay->>API: 付款結果通知
    alt 缺 MerchantID HashKey HashIV
        API-->>ECPay: 0|ECPay Config Missing
        Note over ECPay: 綠界會重送，補齊設定後入帳
    else 設定齊全且驗章通過
        API->>DB: MarkPaid 或 MarkFailed
        API-->>ECPay: 1|OK
    end
```

| participant | 對應 |
|------|------|
| 前台結果頁 | `frontend/components/front/sponsor-result-page.jsx`（本次不改） |
| 後端 API | `GET /api/v1/payments/{trade_no}`、`POST /api/v1/payments/ecpay/callback` |
| 逾時清理 | `backend/internal/service/payment_expiry.go`（新） |

## Risks / Trade-offs

- [後台把 `expired` 顯示為英文原字串] → 另開前端 issue 在 `DON_STATUS` 加「已逾時」標籤；功能不受影響。
- [多副本部署時各副本都會跑清理] → 條件 UPDATE 冪等，同時執行只會有一方更新到列，無副作用。目前也只有單一容器。
- [結果頁在 24 小時後才開啟會顯示付款未完成] → 時限遠大於正常付款時間；若之後補到成功通知，重新整理即顯示已付款。
- [`VerifyCallback` 新增設定檢查改變 `payment` 套件行為] → `ErrNotConfigured` 是新 sentinel，既有 `ErrCheckMacMismatch`／`ErrMerchantMismatch` 不變；以 `ecpay_test.go` 覆蓋三項各自缺漏。
- [背景 goroutine 的錯誤無人看見] → 以 zap `Warn` 記錄，與既有錯誤記錄一致；不影響請求處理。

## Migration Plan

- 無 schema 變更：`status` 欄位已是 `size:16` 字串，`expired`（7 字元）可直接寫入；不加欄位、不加索引。空資料庫與既有資料庫都能直接啟動。
- 首次部署後啟動即執行一次清理，既有超過 24 小時的 `pending` 會一次轉為 `expired`。
- 回滾：還原程式即可；殘留的 `expired` 紀錄在舊版只會被當成未知狀態顯示，`MarkPaid` 仍可把它轉 `paid`，不影響統計。

## 部署備註

- 不新增環境變數、CI secret 或 DNS。部署走既有 Woodpecker CD（Staging → Production），不需 `[OPS]` 任務。

## 執行驗證觀察點

指令在 worktree 根目錄、依 `CLAUDE.md`「## 執行驗證」啟動後執行。`<compose>` 代表 `ADMIN_PASSWORD=ld-check-admin API_PORT=18080 docker compose -f backend/docker-compose.yml -p "ld-check-$(basename "$PWD")"`。

1. 非本系統格式（seed 紀錄 `d1` 存在於資料庫）：`curl -s -o /dev/null -w '%{http_code}' localhost:18080/api/v1/payments/d1` → `404`
2. 非本系統格式的錯誤碼：`curl -s localhost:18080/api/v1/payments/d1 | grep -o '"code":"[A-Z_]*"'` → `"code":"NOT_FOUND"`
3. 格式正確但不存在：`curl -s -o /dev/null -w '%{http_code}' localhost:18080/api/v1/payments/LD000000000000AAAAAA` → `404`
4. 準備逾時資料：`<compose> exec -T db psql -U littleduck -d littleduck -c "INSERT INTO donations (id,date,amt,name,note,status,created_at,updated_at) VALUES ('LD260101000000EXPIR1','2026 / 01 / 01',100,'check','','pending',now()-interval '25 hours',now()-interval '25 hours'),('LD260101000000FRESH1','2026 / 01 / 01',100,'check','','pending',now(),now())"` → `INSERT 0 2`
5. 重啟 api 觸發啟動清理：`<compose> restart api`，再等 `curl -fsS localhost:18080/health` 就緒（上限 60 秒）→ `{"status":"ok","database":"up"}`
6. 逾時紀錄：`curl -s localhost:18080/api/v1/payments/LD260101000000EXPIR1 | grep -o '"status":"[a-z]*"'` → `"status":"expired"`
7. 未逾時紀錄：`curl -s localhost:18080/api/v1/payments/LD260101000000FRESH1 | grep -o '"status":"[a-z]*"'` → `"status":"pending"`
8. 通知回歸（compose 預設已帶 stage 驗章設定，錯誤檢查碼仍回原字串）：`curl -s -X POST localhost:18080/api/v1/payments/ecpay/callback -d 'MerchantID=3002607&MerchantTradeNo=LD260101000000FRESH1&CheckMacValue=BAD'` → `0|CheckMacValue Error`

「驗章設定缺漏回 `0|ECPay Config Missing`」與「只缺返回網址仍處理通知」無法在執行驗證觀察：compose 以 `${VAR:-預設}` 提供 ECPay 設定，傳空值也會套用預設，改由單元測試覆蓋。

## 變異測試目標

- `backend/internal/service/payment_service.go`：`Status()` 的交易編號格式檢查、`HandleECPayCallback` 的設定錯誤分派（任務 2.3、2.4）。
- `backend/internal/service/payment/ecpay.go`：`VerifyCallback` 的三項設定檢查（任務 2.2）。
- `backend/internal/service/payment_expiry.go`：`ExpireStale` 的 cutoff 計算（任務 2.5）。
- `backend/internal/repository/donation_repository.go` 的 `ExpirePendingBefore` 條件（只改 `pending`）沒有 repository 單元測試基礎設施，由執行驗證觀察點 4～7 覆蓋，不列為變異測試目標。
