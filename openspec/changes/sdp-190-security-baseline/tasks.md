# Tasks：sdp-190-security-baseline

後端任務（1–5）全部完成後，前端任務（6–7）才開工。後端檢查在 `backend/` 執行，前端檢查在 `frontend/` 執行（指令見 CLAUDE.md「## 檢查指令」）。每項完成時至少跑該項寫的驗證；後端每項都要 `gofmt -l .` 無輸出。

## 1. 後端：組態、安全標頭與 CORS

- [x] 1.1 [BE] `internal/config` 新增 `CORS_ALLOWED_ORIGINS`（逗號分隔，去空白與結尾斜線，未設時為 `http://localhost:3000`、`http://localhost:3100`）、`TRUSTED_PROXIES`（逗號分隔 IP／CIDR，未設時為 design D1 的預設清單，無法解析就讓 `Load()` 回錯誤）、`TURNSTILE_SECRET_KEY`（選填）；同步更新 `backend/.env.example` 與 `backend/README.md` 的環境變數表。驗證：`go test ./internal/config/...` 涵蓋預設值、自訂值、無效 CIDR fail-fast — 新增 CORS、信任代理、Turnstile secret 組態與 3 支測試
- [x] 1.2 [BE] `internal/pkg/apperror` 新增 `RATE_LIMITED`（429）、`TURNSTILE_FAILED`（403）、`TURNSTILE_UNAVAILABLE`（503）錯誤碼與建構函式。驗證：`go test ./internal/pkg/apperror/...` — 新增 RATE_LIMITED、TURNSTILE_FAILED、TURNSTILE_UNAVAILABLE 錯誤碼與測試
- [x] 1.3 [BE] `middleware.CORS(origins)` 改白名單（回該 Origin 與 `Vary: Origin`，`Allow-Headers` 加 `X-Turnstile-Token`，不回 `*`，OPTIONS 一律 204），新增 `middleware.SecurityHeaders()`（`/swagger/` 以外加 CSP），router 改用兩者並排在 CORS 前加安全標頭；`GIN_MODE=release` 且 CORS 清單只有預設值時寫 warn 日誌（變異測試目標：`backend/internal/middleware/middleware.go` 的 `CORS`）。驗證：`go test ./internal/middleware/... ./internal/router/...` 涵蓋白名單內、白名單外、無 Origin、預檢、swagger 路徑不帶嚴格 CSP — CORS 改白名單並新增 SecurityHeaders，含 8 支 middleware 與 3 支 router 測試
- [x] 1.4 [BE] router 以 `cfg` 的信任清單呼叫 `engine.SetTrustedProxies`。驗證：`go test ./internal/router/...` 以 `httptest` 設定 `RemoteAddr` 驗證「非信任來源帶 `X-Forwarded-For` 時 `ClientIP` 為直接連線端」與「信任來源時取 `X-Forwarded-For` 右側第一個非信任位址」 — router 依信任清單設定 SetTrustedProxies，含 3 支 ClientIP 測試

## 2. 後端：限流、登入防護與留言長度

- [x] 2.1 [BE] 新增 `internal/middleware/status.go` 的 `finalStatus(c)`（design D3）（變異測試目標：`backend/internal/middleware/status.go`）。驗證：`go test ./internal/middleware/...` 涵蓋已寫出回應、`AppError`、非 `AppError`、無錯誤四種情況 — 新增 finalStatus 與 5 支測試
- [x] 2.2 [BE] 新增 `internal/pkg/ratelimit` 固定視窗計數器（可注入時間、回傳 `retryAfter`、每個視窗清除過期 key，不新增第三方依賴）（變異測試目標：`backend/internal/pkg/ratelimit/`）。驗證：`go test -race ./internal/pkg/ratelimit/...` 涵蓋剛好達上限、超過上限、視窗過後恢復、不同 key 獨立、過期 key 被清除 — 新增 ratelimit 固定視窗計數器與 10 支測試
- [x] 2.3 [BE] 新增 `middleware.RateLimit(limiter)`（超過回 `RATE_LIMITED` 並設 `Retry-After` 秒數）與 `middleware.LoginGuard`（15 分鐘內 5 次 401 就封鎖 15 分鐘、成功清除、只計 401；以 `finalStatus` 判斷）（變異測試目標：`backend/internal/middleware/login_guard.go`）。驗證：`go test ./internal/middleware/...` 對照 `specs/request-protection` 的每個 Scenario — 新增 RateLimit 與 LoginGuard middleware，含 10 支測試
- [x] 2.4 [BE] router 掛限流：login 每分鐘 10 次、comments 每 10 分鐘 5 次、payments 每 10 分鐘 10 次，login 另掛 `LoginGuard`（順序見 design「資料流」）；更新 `auth_controller.go`、`comment_controller.go`、`payment_controller.go` 的 swag 註解（429）並執行 `make swag` 重新產生 `docs/`。驗證：`go test ./internal/router/...` 涵蓋第 6 則留言回 429 且帶 `Retry-After`、不同端點計數獨立 — router 掛 login／comments／payments 限流與 LoginGuard，更新 swag 429 與 docs，含 5 支測試
- [x] 2.5 [BE] `comment_service.Create` 先去頭尾空白，再檢查名稱 1–20 字、內容 1–300 字（`utf8.RuneCountInString`），保存去空白後的值；更新 `comment_controller.go` 的 swag 註解並重新產生 `docs/`。驗證：`go test ./internal/service/...` 對照 `specs/comments-api` 的四個 Scenario — 留言去空白並限制名稱 20 字、內容 300 字，更新 swag 與 4 支測試

## 3. 後端：Turnstile

- [x] 3.1 [BE] `feature_service.go` 登記表新增 `turnstile`（名稱「機器人驗證（Turnstile）」，說明寫明「啟用前先以管理員預覽試送一次」，`Default: false`）。驗證：`go test ./internal/service/...` 涵蓋既有資料庫補上 `turnstile` 為停用、`PublicMap` 含 `turnstile` — 登記 turnstile 功能開關（預設停用）並補 2 支測試
- [x] 3.2 [BE] 新增 `internal/service/turnstile`：`Verifier` 介面與 siteverify 實作（form POST、逾時 5 秒、URL 可注入、secret 為空回「未設定」錯誤，日誌不含 secret 與 token）。驗證：`go test ./internal/service/turnstile/...` 以 `httptest` 涵蓋 success true、success false、逾時、非 200、secret 為空 — 新增 turnstile siteverify Verifier 與 8 支 httptest 測試
- [x] 3.3 [BE] 新增 `middleware.Turnstile(verifier, features)` 依 design「Turnstile 判斷」實作，掛到 login、comments、payments（comments、payments 排在 `OptionalAuth` 之後）；更新三個 controller 的 swag 註解（`X-Turnstile-Token` 標頭、403 `TURNSTILE_FAILED`、503 `TURNSTILE_UNAVAILABLE`）並重新產生 `docs/`；`backend/README.md` 補「Turnstile 啟用步驟與被鎖在後台外的復原 SQL」（變異測試目標：`backend/internal/middleware/turnstile.go`）。驗證：`go test ./internal/middleware/... ./internal/router/...` 對照 `specs/bot-verification`「後端驗證 Turnstile token」的每個 Scenario，含讀取開關失敗回 500 — 新增 Turnstile middleware 並掛到 login／comments／payments，補 swag、README 啟用與復原步驟，含 10 支 middleware 與 8 支 router 測試

## 4. 後端：稽核紀錄

- [x] 4.1 [BE] 新增 `model.AuditLog`（欄位見 design「稽核資料表」，`init()` 註冊 AutoMigrate，不改 `internal/database/`）與 `repository.AuditRepository.Create`。驗證：`go test ./internal/model/... ./internal/repository/...`（依既有測試慣例）；執行驗證時在空資料庫與既有資料庫各啟動一次，`handoff.md` 註明為相容的 schema 變更 — 新增 AuditLog model（AutoMigrate 自動註冊）與 AuditRepository.Create，含 3 支 model 測試
- [x] 4.2 [BE] 新增 `service.AuditService.Record`：狀態碼對應 result（2xx `success`、429 `blocked`、其他 `failure`），截斷 actor 64、target 128、user_agent 512 字元，寫入失敗只回錯誤供 middleware 記日誌。驗證：`go test ./internal/service/...` 涵蓋對應、截斷、多位元組字元截斷不產生非法 UTF-8 — 新增 AuditService.Record（結果對應、字元截斷、清理非法 UTF-8），含 7 支測試
- [x] 4.3 [BE] 新增 `middleware.Audit(auditSvc)`（管理員群組，排在 `Auth` 前，只記非 GET）與 `middleware.LoginAudit(auditSvc)`（login 路由最外層）；`AuthController.Login` 綁定後以 `ContextKeyAuditActor` 放入帳號；寫入失敗只寫 zap 錯誤日誌（變異測試目標：`backend/internal/middleware/audit.go`）。驗證：`go test ./internal/middleware/... ./internal/router/...` 對照 `specs/audit-log` 的每個 Scenario，並斷言紀錄中不含請求的密碼、`Authorization` 值與 Turnstile token — 新增 Audit／LoginAudit middleware 並掛到管理員群組與 login，Login 放入稽核帳號，含 15 支 middleware、router、controller 測試

## 5. 後端：整體檢查與交棒

- [x] 5.1 [BE] 依實作定稿 `openapi.yaml`（與 `backend/docs/swagger.yaml` 一致），在 `handoff.md` 記錄新環境變數與部署前置。驗證：在 `backend/` 跑 `gofmt -l .`（無輸出）、`go vet ./...`、`go test ./...` 全過；`API_PORT=18080 docker compose -f backend/docker-compose.yml -p ld-check-sdp-190-security-baseline up -d --build` 後跑 design「執行驗證觀察點」第 1–13 點，結束後 `down -v` — openapi.yaml 定稿（與實作一致）；gofmt、go vet、go test ./... 全過，docker 執行驗證觀察點 1–13 皆符合

## 6. 前端：安全標頭

- [x] 6.1 [FE] 新增 `lib/security-headers.mjs`：`buildCsp({ apiBaseUrl, dev })` 依 `specs/security-headers` 的指令表組 CSP，`apiBaseUrl` 轉 origin，無效值退回 `resolveApiBaseUrl` 的預設；另匯出靜態標頭清單供 `next.config.mjs` 使用（變異測試目標：`frontend/lib/security-headers.mjs`）。驗證：新增 `lib/security-headers.test.mjs`，`npm run test:design` 涵蓋各指令、執行期 API origin、開發模式 `'unsafe-eval'` — 新增 lib/security-headers.mjs（buildCsp、靜態標頭清單）與 5 支測試
- [x] 6.2 [FE] `next.config.mjs` 設 `poweredByHeader: false` 並以 `headers()` 加 HSTS、nosniff、`X-Frame-Options`、`Referrer-Policy`；新增 `proxy.js` 在頁面回應加 CSP（matcher 排除 `_next/static`、`_next/image`、`assets/`）。驗證：`npm run lint`、`npm run typecheck`、`npm run build` 通過；`next start -p 3100` 後跑 design 觀察點第 14–16 點 — next.config.mjs 加靜態標頭並關閉 X-Powered-By，新增 proxy.js 加 CSP；觀察點 14–16 符合

## 7. 前端：Turnstile

- [x] 7.1 [FE] `lib/feature-flags.mjs` 新增 `FEATURES.TURNSTILE = "turnstile"`；`lib/runtime-config.mjs` 的 `renderRuntimeConfigScript` 增加 `turnstileSiteKey`，`app/runtime-config.js/route.js` 讀 `TURNSTILE_SITE_KEY`。驗證：更新 `lib/feature-flags.test.mjs`、`lib/runtime-config.test.mjs`，`npm run test:design` 通過；觀察點第 17 點 — 新增 FEATURES.TURNSTILE 與 runtime-config 的 turnstileSiteKey（TURNSTILE_SITE_KEY），更新測試；觀察點 17 符合
- [x] 7.2 [FE] 新增 `lib/turnstile.mjs`（`TURNSTILE_HEADER`、`turnstileHeaders`、`normalizeSiteKey`）；`lib/api.js` 的 `request`／`apiPost` 支援額外標頭；`store/lake-context.jsx` 的 `login`、`postComment`、`createPayment` 多收 `turnstileToken` 並以標頭送出。驗證：新增 `lib/turnstile.test.mjs`，`npm run test:design`、`npm run typecheck` 通過 — 新增 lib/turnstile.mjs，api 支援額外標頭，login／postComment／createPayment 以 X-Turnstile-Token 送出，含 4 支測試
- [x] 7.3 [FE] 新增 `components/turnstile-widget.jsx`（design D7：以 `FeatureGate` 包住、需要時才載入 `api.js?render=explicit`、`resetKey` 變動時重設、沒有 site key 顯示「機器人驗證未設定」）。驗證：`npm run lint`、`npm run typecheck` 通過 — 新增 TurnstileWidget（FeatureGate、延後載入腳本、resetKey 重設、未設定提示）與 useTurnstileRequired
- [x] 7.4 [FE] 在 `guest-page.jsx`、`article-page.jsx`、`sponsor-fab.jsx`、`admin-shell.jsx` 嵌入元件：元件顯示且尚無 token 時停用送出按鈕，每次送出後重設；在 `design-sync/manifest.json` 為這四個檔案與 `store/lake-context.jsx` 追加 SDP-190 的 `deviations`。驗證：`npm run test:design`、`npm run lint`、`npm run typecheck` 通過；`turnstile` 停用時 `curl -s localhost:3100/guest` 的 HTML 不含 `challenges.cloudflare.com/turnstile` — guest-page、article-page、sponsor-fab、admin-shell 嵌入 TurnstileWidget（無 token 停用送出、送出後重設），manifest 追加 5 筆 SDP-190 deviations；停用時 /guest HTML 不含 turnstile 腳本
- [x] 7.5 [FE] 前端整體檢查。驗證：在 `frontend/` 跑 `npm ci`、`npm run lint`、`npm run typecheck`、`npm run test:design`、`npm run build`、`npm audit --audit-level=high` 全過，並跑 design 觀察點第 14–17 點 — npm ci、lint、typecheck、test:design（48 支）、build、audit（high 以上無）全過，觀察點 14–17 符合

- [x] 7.6 [FE] 退回修正：管理員預覽（turnstile 停用）時不因缺 token 停用送出鈕。新增純函式 `turnstileBlocksSubmit(mode)`，`useTurnstileRequired` 只在 gateMode 為 show 時回 true；同步更新 bot-verification 規格。驗證：`npm run test:design` 涵蓋 show／preview／hide、lint、typecheck、build 通過 — 新增 turnstileBlocksSubmit 與測試

## Workflow follow-up

- user 在 Production 部署前於後端 `.env` 設 `CORS_ALLOWED_ORIGINS`（見 proposal「部署前置」）。
- 啟用 Turnstile 前由 user 在 Cloudflare 建 widget、設定兩端金鑰並以管理員預覽實測。
