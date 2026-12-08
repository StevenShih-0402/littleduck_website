# Spec Delta：e2e-testing

## Purpose

以瀏覽器端對端測試驗證前台到後端的關鍵路徑（管理員登入、留言、贊助付款），並涵蓋 Turnstile 機器人驗證開關與管理員預覽的組合，確保這些路徑在本機能一鍵重現且穩定通過。

## ADDED Requirements

### Requirement: e2e 測試環境可一鍵建立與拆除
專案 SHALL 提供 e2e 專用的執行環境：一個用完即丟的資料庫，以及兩個共用該資料庫的後端實例——一個使用 Cloudflare 官方「固定通過」的 Turnstile 測試 secret，另一個使用「固定失敗」的測試 secret。前台 SHALL 使用 Cloudflare 官方「固定通過」的測試 site key。e2e 環境 MUST NOT 使用任何正式金鑰或正式綠界特店，所用的值 MUST 都是官方公開的測試值。e2e 環境的連接埠 MUST 與執行驗證使用的連接埠（後端 18080、前台 3100）不同，兩者可同時存在。

#### Scenario: 建立環境
- **WHEN** 在 `frontend/` 執行 `npm run e2e:env:up`
- **THEN** 兩個後端實例的 `/health` 都回 `{"status":"ok","database":"up"}`，且資料庫是空的新資料庫（只有種子資料）

#### Scenario: 拆除環境
- **WHEN** 執行 `npm run e2e:env:down`
- **THEN** e2e 的容器與資料都被移除，下次建立時從空資料庫開始

#### Scenario: 執行 e2e
- **WHEN** 環境已建立並已 `npm run build`，在 `frontend/` 執行 `npm run e2e`
- **THEN** Playwright 自動啟動前台並跑完全部 e2e，全部通過時結束碼為 0

### Requirement: e2e 測試彼此隔離
每個測試 MUST 不受其他測試留下的狀態影響：測試結束後 SHALL 把動過的功能開關還原為登記表預設值；依用戶端 IP 計數的限流與登入封鎖 SHALL 以「每個測試使用不同的模擬用戶端 IP」隔離，而不是等待時間窗過期或重啟後端。測試 SHALL 依序執行（單一 worker），因為功能開關是全站共用狀態。

#### Scenario: 開關還原
- **WHEN** 某個測試啟用 `turnstile` 開關後結束（不論成功或失敗）
- **THEN** 下一個測試開始時 `turnstile` 為停用（登記表預設值）

#### Scenario: 封鎖不外溢
- **WHEN** 登入封鎖的測試讓某個模擬 IP 被封鎖
- **THEN** 之後使用其他模擬 IP 的登入測試不會收到 429

#### Scenario: 重跑穩定
- **WHEN** 在同一個環境連續執行 `npm run e2e` 兩次
- **THEN** 兩次都全部通過

### Requirement: 管理員登入 e2e
e2e SHALL 涵蓋後台登入頁的下列情境：

- 帳密正確 → 進入後台主畫面；
- 密碼錯誤 → 留在登入頁並顯示錯誤訊息；
- 同一 IP 15 分鐘內 5 次密碼錯誤 → 之後的登入（含正確帳密）收到 429 並顯示錯誤訊息；
- 同一 IP 每分鐘超過 10 次登入請求 → 收到 429 `RATE_LIMITED`；
- `turnstile` 啟用時：登入頁顯示驗證元件，取得 token 前登入鈕停用，取得後可成功登入；不帶 token 呼叫登入 API 回 403 `TURNSTILE_FAILED`；後端驗證失敗（固定失敗 secret）時回 403 `TURNSTILE_FAILED`。

#### Scenario: 登入成功
- **WHEN** 在 `/admin` 輸入正確帳密並按登入
- **THEN** 畫面顯示後台主畫面的分頁（例：「總覽」「功能開關」）

#### Scenario: 密碼錯誤
- **WHEN** 輸入錯誤密碼並按登入
- **THEN** 登入頁顯示錯誤訊息，仍停留在登入表單

#### Scenario: 登入封鎖
- **WHEN** 同一模擬 IP 連續 5 次密碼錯誤後，再以正確帳密登入
- **THEN** 登入失敗，API 回 429 `RATE_LIMITED`，畫面顯示錯誤訊息

#### Scenario: 登入限流
- **WHEN** 同一模擬 IP 在一分鐘內送出第 11 次登入請求
- **THEN** 該請求回 429 `RATE_LIMITED` 並帶 `Retry-After`

#### Scenario: Turnstile 啟用時登入
- **WHEN** `turnstile` 啟用，開啟 `/admin`
- **THEN** 驗證元件取得 token 前登入鈕為停用；取得 token 後以正確帳密可登入成功

#### Scenario: Turnstile 驗證失敗
- **WHEN** `turnstile` 啟用，對固定失敗 secret 的後端實例帶 token 呼叫登入 API
- **THEN** 回 403 `TURNSTILE_FAILED`

### Requirement: 留言 e2e
e2e SHALL 對留言板（`/guest`）與文章留言（`/blog/<id>`）各自涵蓋：

- 開關（`guestbook`／`article_comments`）啟用時，訪客可送出留言並看到送出成功的回饋；
- 開關停用時，訪客看不到留言表單，已公開的留言照常顯示；
- 長度上限：輸入框最多只能輸入名稱 20 字、內容 300 字；直接呼叫 API 送出名稱 21 字或內容 301 字回 400；
- `turnstile` 啟用時：表單顯示驗證元件，取得 token 前送出鈕停用、取得後可送出；元件無法取得 token（固定失敗 site key）時送出鈕維持停用；不帶 token 呼叫 API 回 403 `TURNSTILE_FAILED`；後端驗證失敗時，畫面顯示錯誤訊息。

#### Scenario: 訪客送出留言
- **WHEN** 開關啟用、`turnstile` 停用，訪客在留言板輸入內容並送出
- **THEN** 留言 API 回成功，畫面顯示送出成功的回饋

#### Scenario: 開關停用
- **WHEN** `guestbook` 停用，訪客開啟 `/guest`
- **THEN** 看不到投書表單與「送出留言」按鈕

#### Scenario: 內容長度上限
- **WHEN** 在內容欄輸入 301 字
- **THEN** 輸入框只保留 300 字；以 API 送出 301 字的內容回 400

#### Scenario: Turnstile 啟用時送出
- **WHEN** `turnstile` 啟用，訪客在文章頁留言
- **THEN** 驗證元件取得 token 前送出鈕停用；取得後送出成功

#### Scenario: Turnstile 元件無法通過
- **WHEN** `turnstile` 啟用，前台使用固定失敗的 site key
- **THEN** 送出鈕維持停用

#### Scenario: 後端驗證失敗
- **WHEN** `turnstile` 啟用，留言請求由固定失敗 secret 的後端實例處理
- **THEN** 畫面顯示機器人驗證未通過的錯誤訊息，留言沒有建立

### Requirement: 贊助付款 e2e
e2e SHALL 涵蓋贊助視窗的付款流程，只驗證到瀏覽器導向綠界測試環境為止，MUST NOT 依賴綠界服務實際回應或付款完成：

- `sponsor` 與 `sponsor_payment` 都啟用時，訪客選擇檔位或輸入自訂金額後送出，瀏覽器以 POST 導向 `https://payment-stage.ecpay.com.tw/` 底下的付款網址，表單含測試特店代號、金額與檢查碼；後端留下一筆 `pending` 的付款紀錄；
- `sponsor_payment` 停用時，訪客看不到贊助浮動按鈕；
- 金額超出 10～20000 元時顯示錯誤、不導向綠界；
- `turnstile` 啟用時：取得 token 前送出鈕停用，取得後可導向綠界。

#### Scenario: 導向綠界測試環境
- **WHEN** 兩個開關都啟用，訪客選擇金額後按「贊助 NT$ …」
- **THEN** 瀏覽器對 `payment-stage.ecpay.com.tw` 送出 POST，表單的 `MerchantID` 為測試特店、`TotalAmount` 等於所選金額、帶 `CheckMacValue`；以表單的 `MerchantTradeNo` 查詢付款狀態為 `pending`

#### Scenario: 付款開關停用
- **WHEN** `sponsor_payment` 停用，訪客開啟首頁
- **THEN** 看不到贊助浮動按鈕

#### Scenario: 金額超出範圍
- **WHEN** 自訂金額輸入 5
- **THEN** 視窗顯示金額範圍錯誤，沒有對綠界送出請求

### Requirement: 管理員預覽不因缺 token 停用送出
`turnstile` 停用時，管理員在同一分頁登入後到前台預覽，表單 SHALL 顯示「停用中・預覽」的驗證元件；即使元件沒有取得 token，送出鈕 MUST NOT 停用，且送出成功。e2e SHALL 對留言與贊助各驗證一次。

#### Scenario: 預覽時缺 token 仍可送出留言
- **WHEN** `turnstile` 停用，管理員登入後開啟 `/guest`，前台使用固定失敗的 site key（元件不會給 token）
- **THEN** 驗證元件區塊標示「停用中・預覽」，「送出留言」鈕可按，送出後留言 API 回成功

#### Scenario: 預覽時缺 token 仍可贊助
- **WHEN** `turnstile` 與 `sponsor_payment` 停用，管理員登入後在前台開啟贊助視窗，前台使用固定失敗的 site key
- **THEN** 贊助視窗標示「停用中・預覽」，送出鈕可按，送出後瀏覽器導向綠界測試環境
