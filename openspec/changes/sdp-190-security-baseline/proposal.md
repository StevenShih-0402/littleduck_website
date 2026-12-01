# Proposal：資安基礎補強與 Cloudflare Turnstile（SDP-190）

## Why

SDP-170 盤點 littleduck_website 時發現應用層缺了幾道基本防線：沒有稽核紀錄，`X-Forwarded-For` 可被偽造，公開寫入端點（登入、留言、贊助）沒有限流與機器人防護，登入沒有暴力破解防護，CORS 全開，前台與 API 都沒有安全標頭。本次補上 SDP-190「要做的事（程式碼）」第 1–4 項。

## What Changes

1. **稽核紀錄**（後端）：新增獨立的 `audit_logs` 資料表。登入（成功、失敗、被擋）與管理員的所有寫入（含刪除文章）各記一筆：操作者、IP、User-Agent、時間、動作、目標、結果、HTTP 狀態碼。不記密碼、權杖、請求內文。
2. **真實 IP 與限流**（後端）：
   - Gin 設定 `SetTrustedProxies`，只信任環境變數 `TRUSTED_PROXIES` 列出的代理（預設為 loopback 與私有網段）。之後的限流、稽核都用這個 IP。
   - `POST /api/v1/auth/login`：每個 IP 每分鐘最多 10 次；同一 IP 15 分鐘內連續失敗 5 次就封鎖 15 分鐘（429）。
   - `POST /api/v1/comments`：每個 IP 每 10 分鐘最多 5 次；`POST /api/v1/payments`：每個 IP 每 10 分鐘最多 10 次。
   - 超過上限回 429、錯誤碼 `RATE_LIMITED`，並帶 `Retry-After`。
   - 留言名稱上限 20 字、內容上限 300 字（與前台輸入框的 `maxLength` 一致），以 Unicode 字元計，先去頭尾空白再檢查。
3. **Cloudflare Turnstile**（方案 A）：
   - 新增功能開關 `turnstile`（機器人驗證），**預設停用**。
   - 前端在留言板投書、文章留言、贊助視窗、後台登入四處嵌入 Turnstile，取得的 token 以請求標頭 `X-Turnstile-Token` 送出。site key 由前端執行期環境變數 `TURNSTILE_SITE_KEY` 經 `/runtime-config.js` 注入。
   - 後端在 `POST /comments`、`/payments`、`/auth/login` 向 Cloudflare siteverify 驗證 token（secret 來自 `TURNSTILE_SECRET_KEY`）。開關啟用時缺 token 或驗證失敗回 403 `TURNSTILE_FAILED`；未設 secret 或 siteverify 無法連線回 503 `TURNSTILE_UNAVAILABLE`（fail-closed）。開關停用時不驗證；帶有效管理員 JWT 且附 token 時仍驗證，供管理員預覽。
4. **安全標頭與 CORS**：
   - 後端所有回應加 `X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy`、`Strict-Transport-Security`，`/swagger/*` 以外加 `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'`。
   - 前端加 CSP（含 `frame-ancestors 'none'`，放行 Turnstile 與綠界付款頁）、HSTS、nosniff、`X-Frame-Options`、`Referrer-Policy`；`next.config.mjs` 設 `poweredByHeader: false`。CSP 的 `connect-src` 要在執行期依 `API_BASE_URL` 組出，所以放在 `proxy.js` 產生。
   - CORS 改為白名單：只對環境變數 `CORS_ALLOWED_ORIGINS` 列出的 Origin 回 `Access-Control-Allow-Origin`（回傳該 Origin 並加 `Vary: Origin`），不再回 `*`。未設定時預設只放行本機開發用的 `http://localhost:3000`、`http://localhost:3100`。

非破壞性：既有端點的路徑、欄位與成功回應都不變，只新增錯誤回應（400 長度、403 `TURNSTILE_FAILED`、429、503）與一個選用標頭。Turnstile 預設停用，合併後行為只有限流、長度上限、CORS 白名單與安全標頭生效。

## 不做

- SDP-190 第 5–9 項：容器非 root、`read_only`、`cap_drop`、compose `logging`；資料庫備份與還原 runbook；CI（映像 digest、Dependabot、Trivy、govulncheck、`.npmrc`）；Playwright e2e；清理（`deploy/drone/`、Production swagger、本機預設密碼、JWT 效期與秘鑰輪替）。
- SDP-190 第 10–11 項：主機 Agent nana 與網關規則檔，等 SDP-194。
- issue 的「user 手動」項目（GitHub 設定、MFA、撤銷舊託管、Woodpecker／Nginx log 保存期限）。
- 方案 B（整站橘雲與 Cloudflare 進站驗證）、`CF-Connecting-IP`。
- `/stats/pageview` 的限流（user 決定的範圍只含登入、留言、贊助）。
- 稽核紀錄的後台查詢畫面與保存期限（本次只寫入，以資料庫查詢）。
- 以 nonce 收緊 CSP 的 `script-src`（Next.js 的內嵌腳本需要 `'unsafe-inline'`，改 nonce 會讓全站改成動態渲染，另開 issue）。
- 修改 `deploy/**` 與各 compose 檔：新環境變數由 user 在部署主機的 `.env` 設定（見 Impact「部署前置」）。

## Capabilities

### New Capabilities

- `audit-log`：稽核紀錄的寫入時機、欄位與禁止記錄的內容。
- `request-protection`：信任代理與真實 IP、公開寫入端點的限流、登入暴力破解防護。
- `bot-verification`：Cloudflare Turnstile 的前後端驗證行為、開關與管理員預覽。
- `security-headers`：前台與 API 的安全回應標頭、CORS 白名單。

### Modified Capabilities

- `comments-api`：新增留言名稱與內容的長度上限。
- `feature-flags`：登記表新增 `turnstile`（預設停用）。

## Impact

### 預計修改的檔案範圍（供判斷能否與其他 issue 並行）

後端（`backend/`）：

| 檔案 | 變動 |
|------|------|
| `internal/config/config.go`（含測試） | 新增 `CORS_ALLOWED_ORIGINS`、`TRUSTED_PROXIES`、`TURNSTILE_SECRET_KEY` |
| `internal/router/router.go` | `SetTrustedProxies`、掛安全標頭、CORS、限流、Turnstile、稽核 middleware |
| `internal/middleware/middleware.go` | CORS 白名單、安全標頭 |
| `internal/middleware/status.go`、`ratelimit.go`、`login_guard.go`、`turnstile.go`、`audit.go`（新增，含測試） | 最終狀態碼判定、限流、登入防護、Turnstile、稽核 middleware |
| `internal/router/router_test.go` | 路由層整合測試（限流、CORS、信任代理） |
| `internal/pkg/ratelimit/`（新增） | 記憶體內固定視窗計數器 |
| `internal/service/turnstile/`（新增） | siteverify 用戶端 |
| `internal/model/audit_log.go`、`internal/repository/audit_repository.go`、`internal/service/audit_service.go`（新增） | 稽核紀錄 |
| `internal/controller/auth_controller.go` | 把嘗試登入的帳號放進 context 供稽核；swag 註解 |
| `internal/controller/comment_controller.go`、`payment_controller.go` | 只改 swag 註解（新增錯誤回應與標頭） |
| `internal/service/comment_service.go` | 長度上限 |
| `internal/service/feature_service.go` | 登記表新增 `turnstile` |
| `internal/pkg/apperror/apperror.go` | 新增 `RATE_LIMITED`、`TURNSTILE_FAILED`、`TURNSTILE_UNAVAILABLE` |
| `docs/`（swag 產物）、`.env.example`、`README.md` | 文件 |

前端（`frontend/`）：

| 檔案 | 變動 |
|------|------|
| `next.config.mjs` | `poweredByHeader: false`、靜態安全標頭 |
| `proxy.js`（新增）、`lib/security-headers.mjs`（新增，含測試） | 執行期組 CSP |
| `lib/runtime-config.mjs`（含測試）、`app/runtime-config.js/route.js` | 注入 `turnstileSiteKey` |
| `lib/feature-flags.mjs`（含測試） | `FEATURES.TURNSTILE` |
| `lib/turnstile.mjs`（新增，含測試）、`components/turnstile-widget.jsx`（新增） | Turnstile 元件 |
| `lib/api.js`、`store/lake-context.jsx` | 請求可帶額外標頭；`login`、`postComment`、`createPayment` 接受 token |
| `components/front/guest-page.jsx`、`article-page.jsx`、`sponsor-fab.jsx`、`components/admin/admin-shell.jsx` | 嵌入 Turnstile |
| `design-sync/manifest.json` | 為上列設計稿對應檔與 `store/lake-context.jsx` 追加 SDP-190 的 `deviations` |

### 風險等級

命中 CLAUDE.md「高風險檔案樣式」：`backend/internal/middleware/**`、`backend/internal/model/**`、`auth_controller.go`、`payment_controller.go`（只改註解）。整體判定**高風險**，合併前要 user 看過 diff。

### API

`POST /api/v1/auth/login`、`POST /api/v1/comments`、`POST /api/v1/payments` 新增選用標頭 `X-Turnstile-Token` 與錯誤回應；`GET /api/v1/features` 多一個 key `turnstile`。詳見 `openapi.yaml`。非破壞性。

### 資料庫

GORM AutoMigrate 新增 `audit_logs` 資料表，不動既有表；為相容的 schema 變更（空資料庫與既有資料庫都能啟動）。

### 部署前置（user 手動，合併後 Production 部署前完成）

| 位置 | 變數 | 說明 |
|------|------|------|
| 後端 Production `.env` | `CORS_ALLOWED_ORIGINS` | **必設**，填前台正式網址（例：`https://<前台主機>`）。未設時只放行 localhost，前台的跨網域 API 呼叫會被瀏覽器擋下 |
| 後端 Staging `.env` | `CORS_ALLOWED_ORIGINS` | 選設：Staging 前台經 Nginx 以同源轉送 `/api/`，不依賴 CORS |
| 後端 `.env`（兩環境） | `TRUSTED_PROXIES` | 選設：預設已涵蓋 Docker 私有網段 |
| 後端 `.env`（兩環境） | `TURNSTILE_SECRET_KEY` | 啟用 `turnstile` 開關前設定 |
| 前端 `.env`（兩環境） | `TURNSTILE_SITE_KEY` | 啟用 `turnstile` 開關前設定；需在 Cloudflare 建 Turnstile widget 並把前台網域加入允許主機 |
