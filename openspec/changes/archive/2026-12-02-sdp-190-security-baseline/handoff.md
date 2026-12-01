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

- **階段**：archived <!-- proposal | backend | frontend | integrating | reviewing | pr-checking | awaiting-approval | archived -->
- **最後完成**：integrator 歸檔
- **下一步**：合併
- **暫停原因**：無
- **更新**：integrator（teshima）— 2026-12-02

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


---

## integrator（teshima）— 收尾

- **重切前 SHA（OLD）**：`dc37431fc2eca3317023e65ee8d837c4b617149d`
- **重切起點（FROM）**：`a0a17035ee5cdb58078af3262fcc36bc1aea85c2`（merge-base，尚無 PR）
- **重切後 commit**：
  - `72259ef` feat(api): 後端安全基線
  - `9a77d8a` feat(web): 前台安全標頭、CSP 與 Turnstile 驗證元件
  - `70a3b6f` docs(openspec): 提案、規格、任務與交接紀錄
- **tree 比對**：`git diff OLD HEAD` 為空
- **PR**：https://github.com/StevenShih-0402/littleduck_website/pull/25
- **附進 PR 的 review.md 備註**：3 條
- **風險**：整體高風險；真實 Turnstile／siteverify 需 Staging 管理員預覽實測；Production 前須設 `CORS_ALLOWED_ORIGINS`；PR 備註 #1 管理員預覽在預設狀態下表單送出鈕停用。
- **收尾 HEAD**：`70a3b6fb8815bdc78a119edcc5e3b0680b4f0ca3`

---

## 主對話 — 退回前端（第 1 次）— 2026-12-01 11:30

- **來源**：第 8 步高風險審批，user 要求先修改（對應 review.md 第 1 輪 #1、第 2 輪 #1）
- **退回對象**：前端（fujimori），前端累計第 1 次
- **原因**：turnstile 停用（預設）且未設 TURNSTILE_SITE_KEY 時，管理員在同一分頁的前台 gateMode 為 preview → useTurnstileRequired() 回 true → 留言板、文章留言、贊助送出鈕永遠停用，SDP-149 管理員預覽無法使用。後端在開關停用時本就放行不帶 token 的管理員請求。bot-verification 規格「元件需要顯示但沒有 site key 時維持送出按鈕停用」與 design Goals「合併後不擋任何表單」矛盾，user 決定以 design Goal 為準。
- **要求**：只有 turnstile 開關真的啟用（mode 為 show）時才因缺 token 停用送出鈕；管理員預覽時元件照常顯示（有 token 就帶上），但不擋送出。同步修正 specs/bot-verification/spec.md 的對應敘述與 Scenario。

---

## frontend（fujimori）— 退回修正（第 1 次）

- **做了什麼**：新增純函式 `turnstileBlocksSubmit(mode)`（`lib/turnstile.mjs`），`useTurnstileRequired` 改為只在 gateMode 為 show 時回 true；preview 時元件照常顯示、有 token 就帶上，但不擋送出（無 site key 也一樣顯示「機器人驗證未設定」不擋送出）。admin-shell 登入頁未登入故 adminPreview 為 false，只會是 show／hide，行為不變且共用同一判斷。`specs/bot-verification/spec.md` 修改「前台表單嵌入 Turnstile」敘述與「未設定 site key」，新增 Scenario「停用時管理員預覽不擋送出」；tasks.md 新增 7.6 [FE]。
- **檢查**：lint 0 error（9 個既有 img 警告）、typecheck、test:design 49/49、build 通過。
- **未完成／mock**：無。真實 Turnstile 畫面仍需 Staging 管理員預覽實測。


---

## integrator（teshima）— 檢查退回

- **退回：第 2 次**（前端累計；前一次為主對話第 8 步審批退回第 1 次）
- **退回對象**：前端 Agent（fujimori）
- **原因**：前端修正（1cdf677）把 `specs/bot-verification/spec.md`「前台表單嵌入 Turnstile」requirement 本文由 410 字加長到 528 字，`openspec validate sdp-190-security-baseline --strict` 出現 WARNING（Requirement text is very long (>500 characters)）並以 exit 1 失敗；修正前的版本此項通過。
- **重現**：`openspec validate sdp-190-security-baseline --strict; echo $?`（目前為 1）。要求：把「管理員預覽不擋送出」等細節移到 Scenario，requirement 本文縮到 500 字內，語意不變。
- **其餘檢查皆通過**：後端 gofmt／vet／`go test -count=1 ./...`；前端 lint 0 error、typecheck、test:design 49/49、build、audit exit 0；`openspec validate --specs` 26 passed；執行驗證專案通用 3 點與本次專屬 17 點全數符合預期（本機無 jq，4–9 改以 python 解析 JSON，結果 false／true／TURNSTILE_FAILED／TURNSTILE_UNAVAILABLE／false／BAD_REQUEST）；服務與容器已停止；無截圖觀察點；變異測試略過（CLAUDE.md 未設定）。


---

## fujimori — 退回第 2 次修正（2026-12-01）

- 採納：specs/bot-verification/spec.md「前台表單嵌入 Turnstile」requirement 本文縮至 348 字；管理員預覽不擋送出、缺 site key 行為已由既有 Scenario（「未設定 site key」「停用時管理員預覽不擋送出」）涵蓋，語意不變。
- 驗證：`openspec validate sdp-190-security-baseline --strict` exit 0。前端程式碼未動。


---

## integrator（teshima）— 檢查通過（第 2 輪，退回修正後）

- **範圍**：db9e80c 只改 `specs/bot-verification/spec.md` 與 `handoff.md`，`git diff --name-only 1cdf677 HEAD` 無前後端程式碼；程式碼相關項目以重跑的快速項目加上上一輪完整結果為準。
- **本輪實際執行**：`openspec validate sdp-190-security-baseline --strict` exit 0；`openspec validate --specs` 26 passed；後端 `gofmt -l .` 無輸出、`go vet ./...` 通過、`go test -count=1 ./...` 全過；前端 `npm run lint` 0 error（9 個既有 `<img>` 警告）、`npm run typecheck` 通過、`npm run test:design` 49/49。
- **沿用上一輪（程式碼未變）**：前端 `npm run build`、`npm audit --audit-level=high`（exit 0）；執行驗證專案通用 3 點與本次專屬 17 點全數符合（見前一節「檢查退回」），本輪不重跑。無截圖觀察點。
- **變異測試**：略過（CLAUDE.md 未設定變異測試）。
- **核對**：tasks.md 無未勾選項；worktree 乾淨且與 origin 一致；無 `openspec/spec-sync.yaml`，規格免同步不適用。
- **風險**：整體高風險；真實 Turnstile／siteverify 需 Staging 管理員預覽實測；Production 前須設 `CORS_ALLOWED_ORIGINS`；CSP 保留 `'unsafe-inline'`。
- **退回**：無（累計：前端 2 次）

---

## integrator（teshima）— 收尾（第 2 次）

- **重切前 SHA（OLD）**：`e59fb1f5d5953080cc176323764580a1dafa4282`
- **重切起點（FROM）**：`70a3b6fb8815bdc78a119edcc5e3b0680b4f0ca3`（上次收尾 HEAD）
- **重切後 commit**：
  - `b0d75b9` fix(web): 管理員預覽時不因缺 Turnstile token 停用送出鈕（SDP-190）
  - `328204c` docs(openspec): SDP-190 預覽不擋送出的規格修正、任務與 PR 前審查第 3 輪紀錄
- **tree 比對**：`git diff OLD HEAD` 為空
- **PR**：https://github.com/StevenShih-0402/littleduck_website/pull/25（已更新內文）
- **附進 PR 的 review.md 備註**：第 3 輪 1 條（預覽無 token 可送出）
- **風險**：整體高風險；真實 Turnstile／siteverify 需 Staging 管理員預覽實測；預覽無 token 也能送出，試送須等元件顯示驗證通過。
- **收尾 HEAD**：`328204c8cedf8037a7f87288df596e9e0a41b834`

---

## integrator（teshima）— 歸檔（2026-12-02）

- **前置**：PR 中檢查已通過、user 已於 2026-12-02 回覆「合併」（高風險）。
- **歸檔**：`openspec archive`，同步 6 個 capability（新增 audit-log、bot-verification、request-protection、security-headers；更新 comments-api、feature-flags，共 +19 requirement）。路徑 `openspec/changes/archive/2026-12-02-sdp-190-security-baseline/`。
- **驗證**：`openspec validate --specs` 30 passed、0 failed。
- **範圍**：只涵蓋 SDP-190 第 1–4 項；第 5–11 項與 user 手動項目未做。
