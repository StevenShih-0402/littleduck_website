# Proposal：sdp-214-e2e-playwright

Linear：SDP-214（parent SDP-190 第 8 項拆出）

## Why

後端單元與整合測試完整，但前台到後端的完整路徑沒有自動化測試。贊助付款、管理員登入只有 CD 的 smoke curl。SDP-190 的 PR 備註也指出：前端 Turnstile 元件與表單的串接沒有自動化測試。功能開關、Turnstile、限流與登入封鎖之間的組合多，人工驗證容易漏。

## What Changes

- 後端新增一份 **e2e 專用的 compose 檔**（`backend/docker-compose.e2e.yml`）：一個用完即丟的 PostgreSQL（tmpfs），加上兩個 api 實例共用同一個資料庫：
  - `api`（主機埠 18090）：`TURNSTILE_SECRET_KEY` 為 Cloudflare 官方「固定通過」測試 secret；
  - `api-ts-fail`（主機埠 18091）：`TURNSTILE_SECRET_KEY` 為官方「固定失敗」測試 secret。
  - 綠界沿用官方公開的 stage 測試特店；CORS 白名單為 e2e 前台 `http://localhost:3200`。
- 前端加入 **Playwright**（`@playwright/test`，只用 Chromium），新增 `frontend/e2e/`、`frontend/playwright.config.mjs` 與 npm scripts（`e2e:env:up`、`e2e:env:down`、`e2e`）。前台以 `next start -p 3200` 啟動，`TURNSTILE_SITE_KEY` 為官方「固定通過」測試 site key。
- 三條 e2e 路徑，每條都涵蓋 `turnstile` 開關的停用與啟用：
  - **管理員登入**：成功、密碼錯誤、限流（每分鐘 10 次）、封鎖（5 次 401 後 429）。
  - **留言**：留言板與文章留言，含名稱 20 字、內容 300 字上限；開關停用時訪客看不到表單。
  - **贊助付款**：送出後瀏覽器以 POST 導向綠界測試環境 `payment-stage.ecpay.com.tw`，e2e 攔截該請求並驗證欄位，不實際進入綠界。
- **管理員預覽**：開關停用、管理員預覽時，就算 Turnstile 沒給 token，送出鈕也不停用，且能送出成功（SDP-190 的修正）。
- 不改任何 API、資料表或前台執行期行為。前台元件只在定位器無法穩定選取時，才補無障礙屬性（`aria-label` 等），不改畫面與邏輯。

## Capabilities

### New Capabilities

- `e2e-testing`：端對端測試的執行環境、測試隔離規則，以及管理員登入、留言、贊助付款三條路徑必須涵蓋的情境（含 Turnstile 開關與管理員預覽）。

### Modified Capabilities

（無：本次不改系統行為，只補測試與測試環境。）

## Impact

### 預計修改的檔案範圍（判斷能否與其他 issue 並行用）

| 端 | 路徑 | 變更 |
|----|------|------|
| 後端 | `backend/docker-compose.e2e.yml` | 新增（命中高風險樣式 `backend/docker-compose*.yml`） |
| 後端 | `backend/README.md` | 新增「e2e 測試環境」一節 |
| 前端 | `frontend/package.json`、`frontend/package-lock.json` | 新增 devDependency `@playwright/test` 與 scripts |
| 前端 | `frontend/playwright.config.mjs` | 新增 |
| 前端 | `frontend/e2e/**` | 新增：fixtures、helpers、三個 spec、README |
| 前端 | `frontend/jsconfig.json` | `include` 加 `e2e`（讓型別檢查涵蓋 e2e） |
| 前端 | `frontend/.gitignore`、`frontend/.dockerignore`、`frontend/eslint.config.mjs` | 忽略 `playwright-report/`、`test-results/`、`e2e/`（只加忽略產物，不動規則） |
| 前端（視需要） | `frontend/components/front/*.jsx`、`frontend/components/admin/admin-shell.jsx` | 只補 `aria-label` 等無障礙屬性 |

- 會跟同時改 `frontend/package.json`／`package-lock.json` 的 issue 衝突；其餘為新增檔案，可並行。
- **API**：無變動（`openapi.yaml` 為 `paths: {}`）。不是破壞性變更。
- **資料表**：無變動。
- **相依套件**：前端新增 devDependency `@playwright/test`。瀏覽器以 `npx playwright install chromium` 下載到使用者快取，不進版控、不進 Docker 映像。
- **外部連線**：e2e 執行時，瀏覽器要能連 `challenges.cloudflare.com`（Turnstile 腳本），後端也要能連同一網域（siteverify）。
- **CI**：本次只做本機執行（issue 的驗證條件為「CI 或本機」）。`.woodpecker/` 不在任何開發 Agent 的寫入範圍，是否接進 Woodpecker 列為待確認問題（見 handoff.md）。e2e 使用的 Turnstile 測試金鑰與綠界測試特店都是官方公開值，不是秘密，所以**不需要新增任何 CI secret 或變數**。
- **風險等級**：命中高風險檔案樣式 `backend/docker-compose*.yml`，整個變更判定為高風險（合併前停下等 user 回覆「合併」）。
