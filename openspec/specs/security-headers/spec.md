# security-headers Specification

## Purpose
規範前台網頁與後端 API 回應必須帶的安全標頭，以及 API 的跨來源（CORS）白名單，降低點擊劫持、MIME 嗅探、跨站腳本與未授權網站呼叫 API 的風險。

## Requirements

### Requirement: API 回應的安全標頭
後端 SHALL 在所有回應（含錯誤回應與 `/health`）加上 `X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy: strict-origin-when-cross-origin`、`Strict-Transport-Security: max-age=31536000`。`/swagger/` 開頭以外的回應 MUST 另加 `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'`。

#### Scenario: API 回應帶安全標頭
- **WHEN** 呼叫 `GET /api/v1/articles`
- **THEN** 回應標頭含 `X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Strict-Transport-Security` 與含 `frame-ancestors 'none'` 的 `Content-Security-Policy`

#### Scenario: Swagger UI 可用
- **WHEN** 開啟 `/swagger/index.html`
- **THEN** 回應不帶 `default-src 'none'` 的 CSP，Swagger UI 可正常載入

### Requirement: 前台網頁的安全標頭
前端 SHALL 在所有頁面回應加上 `Content-Security-Policy`、`Strict-Transport-Security: max-age=31536000`、`X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy: strict-origin-when-cross-origin`，且 MUST NOT 回傳 `X-Powered-By`。

#### Scenario: 首頁回應標頭
- **WHEN** 以 `curl -I` 取得前台首頁
- **THEN** 回應含上述標頭，不含 `X-Powered-By`

### Requirement: 前台 CSP 的資源來源
前台的 CSP SHALL 包含：`default-src 'self'`；`script-src 'self' 'unsafe-inline' https://challenges.cloudflare.com`（開發模式另加 `'unsafe-eval'`）；`style-src 'self' 'unsafe-inline'`；`img-src 'self' data: blob: https:`；`font-src 'self' data:`；`connect-src 'self'` 加上執行期 API 位址的 origin。

#### Scenario: 放行 Turnstile 腳本
- **WHEN** 取得任一前台頁面
- **THEN** CSP 的 `script-src` 含 `https://challenges.cloudflare.com`

### Requirement: 前台 CSP 的嵌入與表單限制
前台的 CSP SHALL 包含：`frame-src https://challenges.cloudflare.com`；`form-action 'self' https://payment-stage.ecpay.com.tw https://payment.ecpay.com.tw`；`frame-ancestors 'none'`；`base-uri 'self'`；`object-src 'none'`。

#### Scenario: 贊助導向綠界不被擋
- **WHEN** 瀏覽者在贊助視窗送出，前端以表單 POST 到綠界付款網址
- **THEN** 表單送出不被 CSP 的 `form-action` 阻擋

#### Scenario: 不允許被嵌入
- **WHEN** 取得任一前台頁面
- **THEN** CSP 含 `frame-ancestors 'none'`

### Requirement: CSP 的 API origin 於執行期決定
前台 CSP 的 `connect-src` 中的 API origin SHALL 在執行期由前端伺服器環境變數 `API_BASE_URL`（與 `/runtime-config.js` 相同的解析規則）決定，同一映像在 Staging 與 Production 各自正確。

#### Scenario: connect-src 依執行期設定
- **WHEN** 前端伺服器以 `API_BASE_URL=https://api.example.com` 啟動
- **THEN** 頁面 CSP 的 `connect-src` 含 `https://api.example.com`

### Requirement: API 的 CORS 白名單
後端 SHALL 只對請求 `Origin` 完全等於環境變數 `CORS_ALLOWED_ORIGINS`（逗號分隔）其中一項的請求，回傳 `Access-Control-Allow-Origin: <該 Origin>` 與 `Vary: Origin`；MUST NOT 回傳 `Access-Control-Allow-Origin: *`。未設定時預設清單為 `http://localhost:3000`、`http://localhost:3100`。允許的請求標頭 MUST 包含 `Content-Type`、`Authorization`、`X-Turnstile-Token`。`OPTIONS` 預檢請求一律回 204；Origin 不在白名單時不帶任何 `Access-Control-Allow-*` 標頭。沒有 `Origin` 的請求（伺服器對伺服器、綠界 callback、curl）MUST 照常處理。

#### Scenario: 白名單內的來源
- **WHEN** 以 `Origin: http://localhost:3100` 呼叫 `GET /api/v1/articles`（預設設定）
- **THEN** 回應含 `Access-Control-Allow-Origin: http://localhost:3100` 與 `Vary: Origin`

#### Scenario: 白名單外的來源
- **WHEN** 以 `Origin: https://evil.example` 呼叫 `GET /api/v1/articles`
- **THEN** 回應不含 `Access-Control-Allow-Origin`

#### Scenario: 沒有 Origin 的請求
- **WHEN** 綠界伺服器呼叫 `POST /api/v1/payments/ecpay/callback`（不帶 Origin）
- **THEN** 依既有付款通知規則處理
