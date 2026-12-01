<!-- handoff.md 範本：複製到 openspec/changes/<change-id>/handoff.md。「狀態」區塊就地改值、永遠反映最新進度；下方各角色紀錄只追加，不改前面的內容。 -->
# Handoff：sdp-190-security-baseline

## 狀態

<!-- 就地改值，不追加。中斷後重新派工時，開發 Agent 以這裡判斷從哪裡接續；不寫 commit SHA（以 git log --grep "wip(<ISSUE-ID>): <任務編號>" 對應）。
  階段由誰寫入：proposal（architect 建立；主對話提交提案時更新「最後完成」）→ backend（後端 Agent 開工）
  → frontend（後端 Agent 交棒，或沒有 [BE] 任務時前端 Agent 開工）→ integrating（最後一個開發 Agent 交接）→ reviewing（integrator 檢查通過；主對話做 PR 前審查）
  → pr-checking（integrator 收尾重切並開 PR 後；主對話做 PR 中檢查）
  → awaiting-approval（只有高風險：主對話等待 user 回覆「合併」）→ archived（integrator 歸檔；之後由 integrator 合併）。
  integrator 檢查、PR 前審查、CI 或 PR 中檢查退回時改回被退回那一端的 backend／frontend（退回 architect 為 proposal）。
  合併隊列失敗不改階段，停下交給 user。 -->

- **階段**：reviewing <!-- proposal | backend | frontend | integrating | reviewing | pr-checking | awaiting-approval | archived -->
- **最後完成**：PR 前審查
- **下一步**：Teshima 收尾
- **暫停原因**：無
- **更新**：主對話 — 2026-12-01 10:28

---

## architect（hikaru）— 2026-12-01 10:00

- **做了什麼**：依 SDP-190「要做的事（程式碼）」第 1–4 項建立提案：`proposal.md`、`design.md`（資料流圖、前後端時序圖、Turnstile 判斷圖、稽核 ER 圖、17 個執行驗證觀察點、變異測試目標）、`specs/`（新增 `audit-log`、`request-protection`、`bot-verification`、`security-headers`；`comments-api`、`feature-flags` 各新增一條 requirement）、`openapi.yaml` 草稿、`tasks.md`（[BE] 16 項、[FE] 7 項）。
- **未完成**：無（實作交後端 Agent，從 1.1 開始）。
- **風險**：
  - 命中高風險檔案樣式（`backend/internal/middleware/**`、`backend/internal/model/**`、`auth_controller.go`、`payment_controller.go` 註解），整體為高風險變更，合併前需 user 看 diff。
  - 錯誤回應由外層 `ErrorHandler` 在 `c.Next()` 之後寫出，內層 middleware 讀 `c.Writer.Status()` 會拿到 200；稽核與登入封鎖要用 design D3 的 `finalStatus`。
  - Production 部署前 user 必須在後端 `.env` 設 `CORS_ALLOWED_ORIGINS`，否則前台跨網域 API 呼叫會被擋（見 proposal「部署前置」）。
  - `turnstile` 啟用後若金鑰設錯，管理員也無法登入關掉開關；復原 SQL 寫在 design「Risks」，任務 3.3 要寫進 `backend/README.md`。
  - 執行驗證觀察點要**依序**執行，限流與登入封鎖會消耗同一 IP 的次數。
- **API 契約變動**：`POST /api/v1/auth/login`、`/comments`、`/payments` 新增選用標頭 `X-Turnstile-Token` 與 403 `TURNSTILE_FAILED`、429 `RATE_LIMITED`、503 `TURNSTILE_UNAVAILABLE`；`POST /comments` 新增長度上限；`GET /features` 多 `turnstile`。非破壞性。
- **退回**：無

---

## backend（yasumi）— 2026-12-01 10:16

- **做了什麼**：[BE] 1.1–5.1 全部完成，每項各一筆 `wip(SDP-190): <任務編號>` commit 並已推送。
  - 組態：`CORS_ALLOWED_ORIGINS`、`TRUSTED_PROXIES`（無法解析 fail-fast）、`TURNSTILE_SECRET_KEY`；`.env.example` 與 `backend/README.md` 已更新。
  - middleware：`CORS(origins)` 白名單、`SecurityHeaders`、`RateLimit`、`LoginGuard`、`Turnstile`、`Audit`、`LoginAudit`、內部 `finalStatus`；新增 `internal/pkg/ratelimit`、`internal/service/turnstile`、`service.AuditService`、`model.AuditLog`、`repository.AuditRepository`。
  - 錯誤碼 `RATE_LIMITED`(429)、`TURNSTILE_FAILED`(403)、`TURNSTILE_UNAVAILABLE`(503)；功能開關 `turnstile`（預設停用）；留言名稱 20 字／內容 300 字（去頭尾空白後以字元計）。
  - 路由順序：login＝`LoginAudit → RateLimit → LoginGuard → Turnstile → controller`；comments／payments＝`RateLimit → OptionalAuth → Turnstile → controller`；管理員群組＝`Audit → Auth`。
  - swag 註解與 `backend/docs/` 已重新產生。
- **與設計的小差異**（行為不變，前端不受影響）：
  - `middleware.Audit`／`LoginAudit` 多收一個 `*zap.Logger`（寫入失敗要記錄日誌）。
  - `router.New` 內部改為 `newEngine(cfg, log, db, deps)`，`deps` 可注入功能開關、Turnstile 驗證器、稽核記錄器與時鐘，供 router 測試避開資料庫；`New` 簽章不變。
  - `Audit`／`LoginAudit` 在 handler panic 時會先以 500 補記一筆再把 panic 交回 `Recovery`（否則 panic 的請求不會留下紀錄）。
  - 稽核欄位寫入前會移除 NUL 與非法 UTF-8（PostgreSQL 不接受），再以字元截斷。
- **新增環境變數與部署前置**：
  - `CORS_ALLOWED_ORIGINS`：**Production 部署前 user 必須在後端 `.env` 設為前台正式網址**（逗號分隔）；未設且 `GIN_MODE=release` 時啟動寫一筆 warn 日誌。Staging 前台同源，不需設。
  - `TRUSTED_PROXIES`：預設已涵蓋私有網段（Docker 網路），部署通常不必設。
  - `TURNSTILE_SECRET_KEY`：選填；啟用 `turnstile` 開關前才需要（步驟與被鎖在後台外的復原 SQL 在 `backend/README.md`）。
  - `backend/docker-compose.*.yml` 沒有改動（staging／prod 以 `env_file: .env` 帶入新變數）。
- **schema 變更**：新增資料表 `audit_logs`，由 AutoMigrate 建立（`init()` 註冊，沒有改 `internal/database/`）。**相容的 schema 變更**：只新增表、不動既有表；已在空資料庫（全新 volume）與既有資料庫（同一 volume 重啟 api）各啟動一次成功，`audit_logs` 建立、`turnstile` 以停用補上、其他開關狀態不變。回滾回舊映像不受影響（表留著）。
- **實際執行**（在 `backend/`）：`gofmt -l .` 無輸出；`go vet ./...` 通過；`go test ./...` 全過；`go test -race ./internal/pkg/ratelimit/ ./internal/middleware/` 通過。
  - 執行驗證：`API_PORT=18080 docker compose -f backend/docker-compose.yml -p ld-check-sdp-190-security-baseline up -d --build` 後依序跑 design 觀察點 1–13，結果皆符合預期（4 回 false、5 回 true、6 `TURNSTILE_FAILED`、7 `TURNSTILE_UNAVAILABLE`、8 false、9 `BAD_REQUEST`、10 `429`、11 `401 401 401 401 401 429`、12 `auth.login:blocked,auth.login:failure,auth.login:success,feature.update:success`、13 回 0）。本機沒有 `jq`，改以 python 取欄位；第一輪因觀察點 5 的 jq 失敗而留下殘值，已清空 `audit_logs`、重啟 api 後依序重跑。結束已 `down -v`。
- **API 契約變動**：`openapi.yaml` 與實作核對後，欄位與草稿一致，只把標題從「草稿」改為「定稿」、版本改為 0.1.0，沒有改動任何欄位。前端要注意：
  - 三個端點的 token 一律放請求標頭 `X-Turnstile-Token`，request body 不變。
  - 403 可能是 `FEATURE_DISABLED` 或 `TURNSTILE_FAILED`、503 可能是 `PAYMENT_UNAVAILABLE` 或 `TURNSTILE_UNAVAILABLE`，以 `code` 區分。
  - 429 `RATE_LIMITED` 帶 `Retry-After`（秒）。
  - 開關 `turnstile` 啟用時，缺 token 一律 403（管理員也是）；停用時管理員帶有效權杖且附 token 才會被驗證（預覽）。
  - CORS 允許的請求標頭已含 `X-Turnstile-Token`；前台跨網域呼叫的 Origin 必須在 `CORS_ALLOWED_ORIGINS`。
- **風險**：
  - 整體為高風險變更（`backend/internal/middleware/**`、`backend/internal/model/**`、`auth_controller.go`、`payment_controller.go`）。
  - 限流與登入封鎖放記憶體，api 重啟歸零；單一容器可接受。
  - 本機觀察點 6、7 只驗證了 siteverify 未設定 secret 的 503 路徑；真實 Cloudflare 驗證（success true）只有 httptest 涵蓋，需 user 在 Staging 以管理員預覽實測。
  - 變異測試指令專案尚未設定，沒有執行。
- **未完成**：無（[BE] 全部勾選）。
- **退回**：無

---

## frontend（fujimori）— 2026-12-01

- **做了什麼**：[FE] 6.1–7.5 全部完成，每項一筆 `wip(SDP-190): <任務編號>` commit 並已推送。
  - 安全標頭：`lib/security-headers.mjs`（`buildCsp`、靜態標頭清單）、`next.config.mjs`（`poweredByHeader: false` 與 HSTS／nosniff／X-Frame-Options／Referrer-Policy）、`proxy.js`（每頁 CSP，API origin 由 `API_BASE_URL` 於執行期決定，matcher 排除 `_next/static`、`_next/image`、`assets/`）。
  - Turnstile：`FEATURES.TURNSTILE`；`/runtime-config.js` 多 `turnstileSiteKey`（`TURNSTILE_SITE_KEY`）；`lib/turnstile.mjs`；`api.js` 支援額外標頭；`login`／`postComment`／`createPayment` 以 `X-Turnstile-Token` 送出；`components/turnstile-widget.jsx`（FeatureGate、腳本延後載入、resetKey 重設、未設定顯示「機器人驗證未設定」）嵌入留言板、文章留言、贊助視窗、後台登入；無 token 時送出鈕停用，每次送出後重設。
  - `design-sync/manifest.json` 追加 5 筆 SDP-190 deviations。
- **新增前端環境變數**：`TURNSTILE_SITE_KEY`（前端伺服器執行期，選填，啟用 turnstile 前才需要）。`API_BASE_URL` 現在也決定 CSP 的 `connect-src`；Staging 同源部署若 API 不同 origin 必須設對。
- **實際執行**（在 `frontend/`）：`npm ci`；`npm run lint`（0 error，9 個既有 `<img>` 警告，非本次造成）；`npm run typecheck` 通過；`npm run test:design` 48 支全過；`npm run build` 通過；`npm audit --audit-level=high` exit 0（僅 7 個 moderate，非本次新增相依）。`next start -p 3100` 後觀察點 14（0）、15（CSP 含 frame-ancestors 'none'、challenges.cloudflare.com、`connect-src 'self' http://localhost:8080`）、16（3）、17（`"turnstileSiteKey":null`）符合；turnstile 停用（後端未啟動，開關讀取失敗視為停用）時 `/guest` HTML 不含 `challenges.cloudflare.com/turnstile`。已停止 next。
- **未驗證／風險**：
  - Turnstile 元件畫面與真實 siteverify 需要真的 site key，本機未跑；由 user 在 Staging 設金鑰後以管理員預覽實測。
  - `script-src` 保留 `'unsafe-inline'`（design D6）；CSP 實際頁面相容性（圖片、字型）請在 Staging 目視確認。
  - 開發模式（`next dev`）CSP 含 `'unsafe-eval'`，只有 `NODE_ENV !== production` 時。
  - 本機 `localhost:3100` 前端對 `localhost:8080` 以外的後端（例 18080）會被 `connect-src` 擋，需設 `API_BASE_URL`。
- **仍依賴 mock**：無（直接串接已定稿的 `openapi.yaml`，未改動契約）。
- **規格免同步**：專案無 `openspec/spec-sync.yaml`，不適用。
- **退回**：無



---

## integrator（teshima）— 檢查通過

- **後端**（`backend/`）：`gofmt -l .` 無輸出；`go vet ./...` 通過；`go test -count=1 ./...` 全過。migration：AutoMigrate 新增 `audit_logs`，執行驗證從空資料庫啟動成功（相容的 schema 變更，沿用後端紀錄的既有庫重啟驗證）。
- **前端**（`frontend/`）：`npm ci`；`npm run lint` 0 error（9 個既有 `<img>` 警告）；`npm run typecheck` 通過；`npm run test:design` 48/48；`npm run build` 通過；`npm audit --audit-level=high` exit 0。
- **規格**：`openspec validate sdp-190-security-baseline --strict` 與 `openspec validate --specs`（26 passed）通過。
- **變異測試**：略過（CLAUDE.md 未設定變異測試）；design 列的 7 個目標未跑。
- **執行驗證（專案通用）**：health ok／database up、`/api/v1/articles` 200、`/blog/a1` 200。
- **執行驗證（本次專屬）**：觀察點 1–17 依序執行，全數符合預期（1 允許來源、2 為 0、3 為 4、4 false、5 true、6 TURNSTILE_FAILED、7 TURNSTILE_UNAVAILABLE、8 false、9 BAD_REQUEST、10 末筆 429（序列 201 201 429 429 429 429）、11 `401 401 401 401 401 429`、12 稽核四種結果齊全、13 為 0、14 為 0、15 CSP 含 frame-ancestors 'none'／challenges.cloudflare.com／connect-src 'self' http://localhost:8080、16 為 3、17 含 turnstileSiteKey:null）。服務已停止、`down -v` 完成、無殘留埠。無截圖觀察點。
- **核對**：tasks.md 無未勾選項；worktree 乾淨且與 origin 一致；前後端 WIP commit 無越界；proposal.md 僅有主對話的提案 commit；無 `openspec/spec-sync.yaml`，規格免同步不適用。
- **風險**：整體高風險（middleware／model／auth／payment 檔案命中）；真實 Cloudflare siteverify 與 Turnstile 元件畫面本機未驗，需 Staging 管理員預覽實測；Production 部署前須設 `CORS_ALLOWED_ORIGINS`；CSP 保留 `'unsafe-inline'`。
- **退回**：無
