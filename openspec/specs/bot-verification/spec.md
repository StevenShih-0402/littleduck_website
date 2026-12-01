# bot-verification Specification

## Purpose
以 Cloudflare Turnstile 擋下自動化程式對公開表單（留言板投書、文章留言、贊助、後台登入）的濫用：前台在表單嵌入驗證元件，後端向 Cloudflare 驗證 token；整套機制由功能開關 `turnstile` 控制，預設停用，可由管理員預覽後再啟用。

## Requirements

### Requirement: 何時需要 Turnstile 驗證
系統 SHALL 在 `POST /api/v1/comments`、`POST /api/v1/payments`、`POST /api/v1/auth/login` 處理前，依下表決定是否驗證請求標頭 `X-Turnstile-Token`。讀取開關失敗時 MUST 回 500，不放行。`POST /api/v1/auth/login` 沒有管理員預覽，只依開關判斷。

| 開關 `turnstile` | 請求帶有效管理員權杖 | 帶 token | 行為 |
|------------------|----------------------|----------|------|
| 啟用 | 不論 | 否 | 403 `TURNSTILE_FAILED` |
| 啟用 | 不論 | 是 | 向 siteverify 驗證 |
| 停用 | 是 | 是 | 向 siteverify 驗證（管理員預覽） |
| 停用 | 其他情況 | 不論 | 不驗證，照常處理 |

#### Scenario: 開關停用時不驗證
- **WHEN** `turnstile` 停用，訪客不帶 token 張貼留言
- **THEN** 依既有留言規則處理（例：回 201），不呼叫 siteverify

#### Scenario: 開關啟用且缺 token
- **WHEN** `turnstile` 啟用，訪客不帶 `X-Turnstile-Token` 張貼留言
- **THEN** 回傳 403、錯誤碼 `TURNSTILE_FAILED`，不建立留言

#### Scenario: 管理員預覽
- **WHEN** `turnstile` 停用，管理員以有效權杖與一個無效 token 張貼留言
- **THEN** 系統向 siteverify 驗證該 token，驗證失敗回 403、錯誤碼 `TURNSTILE_FAILED`

### Requirement: 向 siteverify 驗證 token
需要驗證時，系統 SHALL 以伺服器端 secret（環境變數 `TURNSTILE_SECRET_KEY`）、token 與用戶端 IP 呼叫 Cloudflare siteverify，逾時上限 5 秒。siteverify 回傳 `success: false` 時 MUST 回 403、錯誤碼 `TURNSTILE_FAILED`；secret 未設定、siteverify 逾時或無法連線時 MUST 回 503、錯誤碼 `TURNSTILE_UNAVAILABLE`（fail-closed）。未通過時 MUST NOT 執行原操作。secret 與 token MUST NOT 寫入日誌或稽核紀錄。

#### Scenario: token 驗證失敗
- **WHEN** `turnstile` 啟用，登入請求帶的 token 經 siteverify 回傳 `success: false`
- **THEN** 回傳 403、錯誤碼 `TURNSTILE_FAILED`，不比對帳密、不簽發權杖

#### Scenario: token 驗證成功
- **WHEN** `turnstile` 啟用，贊助付款請求帶的 token 經 siteverify 回傳 `success: true`
- **THEN** 依既有贊助付款規則處理

#### Scenario: secret 未設定
- **WHEN** `turnstile` 啟用、未設 `TURNSTILE_SECRET_KEY`，訪客帶 token 張貼留言
- **THEN** 回傳 503、錯誤碼 `TURNSTILE_UNAVAILABLE`，不建立留言

#### Scenario: siteverify 無法連線
- **WHEN** `turnstile` 啟用，siteverify 逾時
- **THEN** 回傳 503、錯誤碼 `TURNSTILE_UNAVAILABLE`

### Requirement: 前台表單嵌入 Turnstile
前台 SHALL 在留言板投書、文章留言、贊助視窗、後台登入四處表單，依功能開關 `turnstile` 的顯示模式（見 `feature-flags`「前台依開關顯示操作區塊」）嵌入 Turnstile 驗證元件。開關啟用時，取得 token 前送出按鈕 MUST 為停用；送出時 MUST 以請求標頭 `X-Turnstile-Token` 帶上 token；每次送出後（不論成敗）MUST 重設元件，不重複使用 token。site key MUST 於執行期由前端伺服器環境變數 `TURNSTILE_SITE_KEY` 經 `/runtime-config.js` 注入。Turnstile 腳本 MUST 只在元件需要顯示時才載入。管理員預覽與缺 site key 的行為見下列情境。

#### Scenario: 開關停用時表單照舊
- **WHEN** `turnstile` 停用，一般瀏覽者開啟留言板
- **THEN** 投書表單照常顯示、沒有 Turnstile 元件，且頁面不載入 Turnstile 腳本

#### Scenario: 開關啟用時需完成驗證
- **WHEN** `turnstile` 啟用，瀏覽者開啟文章頁留言表單
- **THEN** 表單顯示 Turnstile 元件，完成驗證前「送出留言」按鈕不可按

#### Scenario: 後台登入
- **WHEN** `turnstile` 啟用，開啟後台登入頁
- **THEN** 登入表單顯示 Turnstile 元件，送出時帶 `X-Turnstile-Token`

#### Scenario: 未設定 site key
- **WHEN** `turnstile` 啟用但前端未設定 `TURNSTILE_SITE_KEY`
- **THEN** 表單顯示「機器人驗證未設定」，送出按鈕停用

#### Scenario: 停用時管理員預覽不擋送出
- **WHEN** `turnstile` 停用，管理員在前台預覽留言表單（不論有無 `TURNSTILE_SITE_KEY`）
- **THEN** 表單顯示 Turnstile 元件（或「機器人驗證未設定」），標示「停用中・預覽」，送出按鈕不因缺 token 停用；有 token 時仍以 `X-Turnstile-Token` 帶上
