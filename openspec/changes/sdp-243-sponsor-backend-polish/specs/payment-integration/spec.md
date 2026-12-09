## ADDED Requirements

### Requirement: 待付款逾時
系統 SHALL 在服務啟動時與之後每小時，把建立時間超過 24 小時、`status` 仍為 `pending` 的贊助紀錄更新為 `expired`。此動作 MUST 只改變 `pending` 的紀錄，MUST NOT 刪除任何紀錄，也 MUST NOT 改動 `paid`、`failed` 的紀錄。單次清理失敗時 MUST 記錄錯誤並在下一輪重試，不得讓服務終止。

#### Scenario: 超過時限的待付款
- **WHEN** 有一筆 `pending` 紀錄建立於 25 小時前，清理執行
- **THEN** 該紀錄 `status` 為 `expired`，其餘欄位不變

#### Scenario: 未超過時限的待付款
- **WHEN** 有一筆 `pending` 紀錄建立於 23 小時前，清理執行
- **THEN** 該紀錄維持 `pending`

#### Scenario: 已付款或失敗的舊紀錄
- **WHEN** 有建立於 25 小時前、`status` 為 `paid` 或 `failed` 的紀錄，清理執行
- **THEN** 紀錄狀態不變

#### Scenario: 啟動時清理
- **WHEN** 服務啟動時資料庫已有超過時限的 `pending` 紀錄
- **THEN** 啟動後不需等滿一小時，這些紀錄即為 `expired`

#### Scenario: 清理失敗不中斷服務
- **WHEN** 某一輪清理遇到資料庫錯誤
- **THEN** 服務照常運作，下一輪再次嘗試

#### Scenario: 逾時不影響統計
- **WHEN** 資料庫有一筆 `expired` 與一筆 `paid` 紀錄
- **THEN** 後台累計贊助只計入 `paid` 那筆

## MODIFIED Requirements

### Requirement: 後台贊助紀錄清單
系統 SHALL 提供需管理員身分的唯讀端點，列出贊助紀錄（日期、金額、贊助者名稱、備註、付款狀態 `status`、付款完成時間 `paid_at`、綠界交易編號 `ecpay_trade_no`、付款方式 `payment_type`）。`status` 為 `pending`、`paid`、`failed`、`expired` 之一；SDP-104 之前就存在的紀錄 MUST 視為 `paid`。

#### Scenario: 後台讀取贊助紀錄
- **WHEN** 管理員以有效權杖呼叫贊助紀錄清單端點
- **THEN** 回傳 200 與贊助紀錄清單，每筆含 `status`

#### Scenario: 未授權讀取
- **WHEN** 未帶有效權杖呼叫贊助紀錄清單端點
- **THEN** 回傳 401，不回傳紀錄

#### Scenario: 既有紀錄升級後的狀態
- **WHEN** 以 SDP-104 之前已有贊助紀錄的資料庫啟動服務
- **THEN** 服務啟動成功，既有紀錄的 `status` 為 `paid`

#### Scenario: 逾時紀錄仍列出
- **WHEN** 資料庫有 `expired` 紀錄時呼叫清單端點
- **THEN** 該紀錄照常列出，`status` 為 `expired`

### Requirement: 綠界付款結果通知
系統 SHALL 在 `POST /api/v1/payments/ecpay/callback` 接收綠界以 `application/x-www-form-urlencoded` 送來的付款結果，一律以 HTTP 200、`text/plain` 回應：處理成功（含重複通知）回 `1|OK`，驗證失敗回 `0|<原因>`。此端點 MUST NOT 受功能開關影響；只有 CheckMacValue、MerchantID、金額都相符的通知能改變紀錄狀態，且 `paid` 的紀錄 MUST NOT 被改回其他狀態。處理通知只要求 MerchantID、HashKey、HashIV 齊全；`ECPAY_RETURN_URL`、`ECPAY_CLIENT_BACK_URL` 是否設定 MUST NOT 影響通知處理。

#### Scenario: 付款成功通知
- **WHEN** 綠界送來 CheckMacValue 正確、`RtnCode=1`、`TradeAmt` 與紀錄相符的通知
- **THEN** 回應 `1|OK`，該紀錄 `status` 為 `paid`，`paid_at`、`ecpay_trade_no`、`payment_type` 有值

#### Scenario: 重複通知
- **WHEN** 同一筆成功通知再送一次
- **THEN** 回應 `1|OK`，紀錄維持 `paid`，`paid_at` 不變

#### Scenario: 檢查碼錯誤
- **WHEN** 驗章設定齊全，通知的 `CheckMacValue` 與重新計算的值不符
- **THEN** 回應 `0|CheckMacValue Error`，紀錄狀態不變

#### Scenario: 驗章設定缺漏
- **WHEN** MerchantID、HashKey、HashIV 任一未設定時收到通知
- **THEN** 回應 `0|ECPay Config Missing`，不嘗試驗章，紀錄狀態不變

#### Scenario: 只缺返回網址設定仍處理通知
- **WHEN** MerchantID、HashKey、HashIV 齊全但 `ECPAY_RETURN_URL` 或 `ECPAY_CLIENT_BACK_URL` 為空，綠界送來合法的付款成功通知
- **THEN** 照常處理並回應 `1|OK`，紀錄 `status` 為 `paid`

#### Scenario: 商店代號不符
- **WHEN** 通知 CheckMacValue 正確但 `MerchantID` 與設定不同
- **THEN** 回應 `0|MerchantID Error`，紀錄狀態不變

#### Scenario: 查無交易
- **WHEN** 通知的 `MerchantTradeNo` 沒有對應的贊助紀錄
- **THEN** 回應 `0|Order Not Found`

#### Scenario: 金額不符
- **WHEN** 通知的 `TradeAmt` 與紀錄的 `amt` 不同
- **THEN** 回應 `0|Amount Mismatch`，紀錄狀態不變

#### Scenario: 付款失敗通知
- **WHEN** 綠界對 `pending` 紀錄送來驗證通過、`RtnCode` 不為 1 的通知
- **THEN** 回應 `1|OK`，紀錄 `status` 為 `failed`

#### Scenario: 已付款不被覆寫為失敗
- **WHEN** 對已是 `paid` 的紀錄送來 `RtnCode` 不為 1 的通知
- **THEN** 回應 `1|OK`，紀錄維持 `paid`

#### Scenario: 逾時後補到付款成功通知
- **WHEN** 對 `expired` 紀錄送來驗證通過、`RtnCode=1`、金額相符的通知
- **THEN** 回應 `1|OK`，紀錄 `status` 為 `paid`

#### Scenario: 逾時後收到付款失敗通知
- **WHEN** 對 `expired` 紀錄送來驗證通過、`RtnCode` 不為 1 的通知
- **THEN** 回應 `1|OK`，紀錄維持 `expired`

#### Scenario: 模擬付款
- **WHEN** 通知帶 `SimulatePaid=1`
- **THEN** 回應 `1|OK`，紀錄狀態不變

#### Scenario: 功能停用時仍處理通知
- **WHEN** `sponsor_payment` 已停用，綠界送來合法的付款成功通知
- **THEN** 照常處理並回應 `1|OK`

### Requirement: 查詢付款狀態
系統 SHALL 提供公開的 `GET /api/v1/payments/{trade_no}`，回傳 `{trade_no, amount, status}`；MUST NOT 回傳贊助者名稱、留言或綠界交易細節。此端點不受功能開關影響。`trade_no` MUST 符合本系統交易編號格式（`LD` 開頭、共 20 碼：`LD` + 12 位數字 + 6 碼大寫英數），不符時 MUST 回 404 `NOT_FOUND`，不查詢資料庫。`status` 為 `pending`、`paid`、`failed`、`expired` 之一。

#### Scenario: 查詢存在的交易
- **WHEN** 以剛建立的 `trade_no` 查詢
- **THEN** 回傳 200，`data.status` 為 `pending`，`data.amount` 為建立時的金額

#### Scenario: 查無交易
- **WHEN** 以格式正確但不存在的 `trade_no` 查詢
- **THEN** 回傳 404 `NOT_FOUND`

#### Scenario: 非本系統格式的編號
- **WHEN** 以 `d1`、小寫 `ld` 開頭、長度不是 20 碼、或含非英數字元的編號查詢（包含資料庫中確實存在的 seed 紀錄 `d1`～`d6`）
- **THEN** 回傳 404 `NOT_FOUND`，不回傳金額與狀態

#### Scenario: 查詢逾時的交易
- **WHEN** 以已被標為 `expired` 的 `trade_no` 查詢
- **THEN** 回傳 200，`data.status` 為 `expired`
