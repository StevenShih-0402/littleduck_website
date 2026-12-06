# Design：sdp-214-e2e-playwright

## Context

動機見 proposal.md「Why」，要涵蓋的情境見 `specs/e2e-testing/spec.md`。以下是決定做法的現況與限制：

- **前台直接呼叫後端**：瀏覽器以 `window.__LD_RUNTIME_CONFIG__.apiBaseUrl`（伺服器環境變數 `API_BASE_URL` 經 `/runtime-config.js` 注入）呼叫後端，CSP 的 `connect-src` 只允許這個 origin（`frontend/proxy.js`、`frontend/lib/security-headers.mjs`）。Turnstile site key 也由同一支腳本注入（`TURNSTILE_SITE_KEY`）。
- **Turnstile 後端驗證**：`TURNSTILE_SECRET_KEY` 在啟動時讀一次（`backend/internal/config/config.go`），同一個後端行程只能有一種 secret 行為。`backend/docker-compose.yml` 沒有傳入這個變數。
- **Cloudflare 官方測試金鑰**（公開值，不是秘密）：

  | 用途 | 值 | 行為 |
  |------|----|------|
  | site key | `1x00000000000000000000AA` | 固定通過（可見元件），產生 dummy token `XXXX.DUMMY.TOKEN.XXXX` |
  | site key | `2x00000000000000000000AB` | 固定失敗（可見元件），不給 token |
  | secret | `1x0000000000000000000000000000000AA` | 固定通過 |
  | secret | `2x0000000000000000000000000000000AA` | 固定失敗 |

  測試 secret 只接受 dummy token；正式 secret 會拒絕 dummy token。Playwright 用正式 site key 會被判定為機器人，所以 e2e 一律用測試金鑰。
- **限流與登入封鎖放在後端記憶體、依用戶端 IP 計數**（`backend/internal/router/router.go`、`backend/internal/middleware/login_guard.go`）：登入每分鐘 10 次、留言每 10 分鐘 5 次、付款每 10 分鐘 10 次、5 次 401 封鎖 15 分鐘。e2e 一次會送出超過這些上限的請求。
- **用戶端 IP**：直接連線端在 `TRUSTED_PROXIES`（預設為私有網段）內時，後端採用 `X-Forwarded-For`，從右側取第一個非信任位址（`backend/README.md`）。瀏覽器經 Docker 發布埠連到後端時，連線端是 Docker 閘道（172.16.0.0/12），屬信任範圍。
- **綠界**：贊助視窗以 DOM 建立 `<form method=post>` 送往後端回傳的 `action_url`（`frontend/components/front/sponsor-fab.jsx`）；stage 環境是 `https://payment-stage.ecpay.com.tw/...`。綠界尚未開通，不驗證付款完成。
- **寫入範圍**：開發 Agent 只能寫 `backend/`、`frontend/` 與變更目錄，`.woodpecker/`、`docs/`、根目錄 `CLAUDE.md` 都寫不到。

## Goals / Non-Goals

**Goals：**

- 本機一行指令建立 e2e 環境、一行指令跑完全部 e2e，連續重跑穩定通過。
- e2e 環境與 Teshima 執行驗證的環境（18080／3100）可同時存在。
- 打真正的後端與真正的 Cloudflare 測試端點，不 mock 後端 API。

**Non-Goals：**

- 不接進 Woodpecker CI（見「待確認」；若要做另開 issue）。
- 不驗證綠界付款完成、付款結果通知（callback）與結果頁輪詢。
- 不做跨瀏覽器（只用 Chromium）、不做視覺回歸。
- 不改 API、資料表、功能開關登記表或前台行為。

## Decisions

### D1. 兩個後端實例共用一個資料庫，分別掛「固定通過」與「固定失敗」secret

`backend/docker-compose.e2e.yml`（compose project 名稱 `ld-e2e`）：

| 服務 | 主機埠 | 重點設定 |
|------|--------|----------|
| `db` | 不對外 | `postgres:16`，資料放 tmpfs，`down -v` 後全清 |
| `api` | 18090 | `TURNSTILE_SECRET_KEY=1x…AA`；`CORS_ALLOWED_ORIGINS=http://localhost:3200`；`GIN_MODE=release`；綠界沿用 stage 測試特店（3002607）；`ECPAY_CLIENT_BACK_URL=http://localhost:3200/sponsor/result`；`ADMIN_USERNAME=admin`、`ADMIN_PASSWORD=admin1234`、`JWT_SECRET` 為 e2e 專用固定字串、`JWT_TTL=1h` |
| `api-ts-fail` | 18091 | 同 `api`，但 `TURNSTILE_SECRET_KEY=2x…AA`；`depends_on: api（service_healthy）` |

- 兩個 api 都加 healthcheck（沿用 `docker-compose.prod.yml` 的 `wget /health` 寫法），讓 `docker compose up --wait` 能等到就緒。
- `api-ts-fail` 等 `api` healthy 才啟動，避免兩個行程同時對空資料庫跑 AutoMigrate 與種子資料。
- 兩者共用資料庫，所以功能開關的狀態一致：測試只要在 `api` 切開關，`api-ts-fail` 也看得到。
- **替代方案**：(a) 測試中途改 secret 重啟後端，慢且難並存；(b) 只用一個 secret，以假 token 製造失敗，但官方文件沒有保證測試 secret 對非 dummy token 的行為，不穩。

### D2. 前台由 Playwright `webServer` 以 `next start -p 3200` 啟動

- 環境變數：`API_BASE_URL=http://localhost:18090`、`TURNSTILE_SITE_KEY=1x00000000000000000000AA`。
- 需要先 `npm run build`（建置產物與環境無關，可與執行驗證共用同一份 `.next`）；`reuseExistingServer` 本機為 true。
- `npm run e2e` 不自動 build，避免每次跑測試都重建；`frontend/e2e/README.md` 寫明順序。

### D3. 依測試切換「固定失敗」的 site key 與後端：以 Playwright route 改寫

- **固定失敗 site key**：攔截 `/runtime-config.js`，把回應中的 `turnstileSiteKey` 換成 `2x00000000000000000000AB`（其餘照原回應）。前台不需要為測試新增任何旗標。
- **固定失敗 secret**：攔截瀏覽器送往 `http://localhost:18090/api/v1/<端點>` 的寫入請求，以 `route.fetch({ url: <換成 18091 的同路徑> })` 轉給 `api-ts-fail` 再回填。請求仍是真的後端處理，只是換一個實例；瀏覽器看到的 origin 不變，CSP 不受影響。
- API 層的情境（不帶 token、超過長度、限流）直接用 Playwright 的 `request` 呼叫後端，不經過畫面。

### D4. 限流與封鎖以「每個測試一個模擬 IP」隔離

- fixture 為每個測試配一個 TEST-NET 位址（`203.0.113.0/24`、`198.51.100.0/24` 依序遞增），攔截送往後端的請求，以 `route.continue({ headers })` 加上 `X-Forwarded-For: <模擬 IP>`；`request` 呼叫直接帶這個標頭。
- 後端看到的連線端是 Docker 閘道（信任範圍），所以會採用這個位址作為用戶端 IP，限流與封鎖只影響該測試。
- **替代方案**：(a) 用環境變數放寬或關閉限流——會在後端新增只為測試存在的安全設定，且無法測到限流本身；(b) 每個檔案重啟後端——慢，且封鎖測試仍會影響同檔案其他測試。
- **退路**：若 `route.continue` 加標頭在 CORS 下不生效，改以 `page.route` 的 `route.fetch` 帶標頭轉發；仍不行時寫進 handoff.md 回報，不得改成放寬限流。

### D5. 功能開關由 fixture 透過管理員 API 設定，測試後還原

- fixture 以 `request` 登入取得 JWT（`turnstile` 啟用時帶 dummy token `XXXX.DUMMY.TOKEN.XXXX`），用 `PUT /api/v1/features/:key` 設定開關；`afterEach` 依 `GET /api/v1/admin/features` 把全部開關還原為登記表預設值（預設值寫成常數，與 `featureRegistry` 對齊：`sponsor`、`guestbook`、`article_comments` 為 true，`sponsor_payment`、`turnstile` 為 false）。
- Playwright 設定 `workers: 1`、`fullyParallel: false`：開關是全站共用狀態。
- 管理員預覽需要「同一分頁」的 sessionStorage 權杖，所以預覽情境走畫面登入 `/admin` 後再到前台，不直接寫 sessionStorage。

### D6. 綠界只驗證到導向 stage 為止：攔截不放行

- `page.route('https://payment-stage.ecpay.com.tw/**')` 攔截表單 POST，檢查 method、`MerchantID=3002607`、`TotalAmount`、`CheckMacValue` 存在，以一段固定的 HTML 回應，不打到綠界。
- 再以表單的 `MerchantTradeNo` 呼叫 `GET /api/v1/payments/:trade_no`，確認後端紀錄為 `pending`。
- **替代方案**：真的導向綠界 stage 頁面——綠界服務可用性與回應速度不受控，會讓 e2e 不穩。

### D7. 定位器優先用角色與文字

- 用 `getByRole`、`getByPlaceholder`、`getByText`（例：「送出留言」「登入後台 →」「贊助 NT$ 50」「停用中・預覽」）。
- 只有無法穩定定位時才在元件補 `aria-label`，不新增 `data-testid`、不改畫面。改到設計稿對應的檔案時，`frontend/design-sync/manifest.json` 的雜湊對應要維持正確（只改屬性、不改設計來源，通常不需更新 manifest；若 `npm run test:design` 失敗則依 design-sync 規則處理）。

### D8. 檔案與 scripts

```
frontend/
├── playwright.config.mjs      # baseURL http://localhost:3200、chromium、workers 1、webServer
└── e2e/
    ├── README.md              # 前置、指令、環境變數、常見失敗
    ├── fixtures.mjs           # 模擬 IP、管理員 API、開關還原、site key／後端切換
    ├── admin-login.spec.mjs
    ├── comments.spec.mjs
    └── sponsor.spec.mjs
```

| script | 內容 |
|--------|------|
| `e2e:env:up` | `docker compose -f ../backend/docker-compose.e2e.yml -p ld-e2e up -d --build --wait` |
| `e2e:env:down` | `docker compose -f ../backend/docker-compose.e2e.yml -p ld-e2e down -v` |
| `e2e` | `playwright test` |

- e2e 程式碼用 `.mjs`，納入 `jsconfig.json` 的 `include`，跟其他程式碼一樣過 `npm run lint` 與 `npm run typecheck`。
- `npm run test:design` 不會跑到 e2e（它只跑 `scripts/` 與 `lib/` 的 `node --test`）。
- `playwright-report/`、`test-results/` 加進 `.gitignore` 與 ESLint 的忽略產物清單；`e2e/`、`playwright.config.mjs` 加進 `.dockerignore`，不進正式映像。

## 資料流圖

```mermaid
flowchart LR
    %% 宣告區
    subgraph Runner["Playwright（主機）"]
        Spec("測試 spec")
        Fixture("fixtures")
        Browser("Chromium")
    end
    subgraph Web["前台 :3200"]
        NextStart("next start")
        RuntimeCfg("/runtime-config.js")
    end
    subgraph Compose["ld-e2e compose"]
        ApiPass("api :18090")
        ApiFail("api-ts-fail :18091")
        Db[("PostgreSQL tmpfs")]
    end
    subgraph External["外部"]
        CfTurnstile("challenges.cloudflare.com")
        EcpayStub(["綠界 stage（攔截）"])
    end

    %% 連線區
    Spec --> Fixture
    Spec --> Browser
    Fixture -- "切開關、還原" --> ApiPass
    Browser --> NextStart
    Browser -- "site key 可被改寫" --> RuntimeCfg
    Browser -- "載入元件、取 token" --> CfTurnstile
    Browser -- "API＋X-Forwarded-For" --> ApiPass
    Browser -. "route 轉發" .-> ApiFail
    Browser -- "表單 POST" --> EcpayStub
    ApiPass -- "siteverify" --> CfTurnstile
    ApiFail -- "siteverify" --> CfTurnstile
    ApiPass --> Db
    ApiFail --> Db
```

- 虛線：只有「後端驗證失敗」情境，瀏覽器的寫入請求才由 fixture 轉給 `api-ts-fail`。
- 依據：`backend/internal/router/router.go`、`backend/internal/middleware/turnstile.go`、`frontend/app/runtime-config.js/route.js`、`frontend/components/turnstile-widget.jsx`、`frontend/components/front/sponsor-fab.jsx`

## 前後端互動時序圖

以「`turnstile` 啟用時，訪客贊助並導向綠界」為例：

```mermaid
sequenceDiagram
    participant Test as 測試
    participant Br as Chromium
    participant Web as 前台
    participant Api as api
    participant Cf as Cloudflare
    participant Ecpay as 綠界 stage

    Test->>Api: 登入取得 JWT（模擬 IP）
    Test->>Api: PUT features turnstile、sponsor_payment = true
    Test->>Br: 開啟首頁
    Br->>Web: GET / 與 /runtime-config.js
    Web-->>Br: 頁面與 site key 1x…AA
    Br->>Api: GET /api/v1/features
    Api-->>Br: 開關對照表
    Br->>Cf: 載入 Turnstile 元件
    Cf-->>Br: dummy token
    Note over Br: 送出鈕由停用轉為可按
    Br->>Api: POST /api/v1/payments（X-Turnstile-Token）
    Api->>Cf: siteverify（secret 1x…AA）
    Cf-->>Api: success
    Api-->>Br: action_url 與表單參數
    Br->>Ecpay: 表單 POST
    Note over Test,Ecpay: route 攔截，檢查欄位後回固定 HTML
    Test->>Api: GET /api/v1/payments/{trade_no}
    Api-->>Test: status pending
    Test->>Api: 還原全部開關
```

- 登入與留言的時序相同，只是寫入端點換成 `POST /api/v1/auth/login`、`POST /api/v1/comments`；「後端驗證失敗」情境的寫入請求改由 `api-ts-fail` 回 403 `TURNSTILE_FAILED`。
- 依據：`frontend/store/lake-context.jsx`、`backend/internal/service/payment_service.go`

## 執行驗證觀察點

本次變更的行為就是 e2e 本身，所以觀察點是建立 e2e 環境並跑完 e2e。指令在 worktree 根目錄執行，可與 `CLAUDE.md` 的執行驗證環境（18080／3100）同時存在；前台建置沿用執行驗證已跑過的 `npm run build`。第一次執行前要在 `frontend/` 跑 `npx playwright install chromium`（需要連外網路，下載到使用者快取）。

1. `(cd frontend && npm run e2e:env:up) && curl -s localhost:18090/health && curl -s localhost:18091/health` → 兩行都是 `{"status":"ok","database":"up"}`
2. `(cd frontend && npm run e2e -- --reporter=line); echo "exit=$?"` → 最後一行 `exit=0`，摘要只有 passed、沒有 failed 與 flaky，且 `admin-login`、`comments`、`sponsor` 三個 spec 都有出現
3. 不拆環境，再跑一次第 2 步 → 同樣 `exit=0`（驗證測試隔離，對應規格「重跑穩定」）
4. `curl -s localhost:18090/api/v1/features` → `data` 中 `turnstile` 與 `sponsor_payment` 為 `false`、`sponsor`、`guestbook`、`article_comments` 為 `true`（開關已還原）
5. 拆除：`(cd frontend && npm run e2e:env:down) && docker ps --filter name=ld-e2e -q | wc -l` → `0`

## 變異測試目標

無。本次只新增測試與測試環境，不改任何執行期邏輯（權限檢查、狀態機、金額驗證都沒有動），沒有需要驗證測試有效性的關鍵模組。

## Risks / Trade-offs

- [依賴外部網路：Cloudflare 腳本與 siteverify] → 用官方測試金鑰，行為固定；`frontend/e2e/README.md` 寫明離線時 Turnstile 相關測試會失敗，並說明如何辨識（元件顯示「機器人驗證載入失敗」或 API 回 503 `TURNSTILE_UNAVAILABLE`）。
- [模擬 IP 依賴預設 `TRUSTED_PROXIES` 信任 Docker 閘道] → e2e compose 不設定 `TRUSTED_PROXIES`，沿用預設；README 註明若改了這個值，限流隔離會失效。
- [管理員預覽送出的留言、贊助會寫入資料庫] → e2e 資料庫是 tmpfs，`e2e:env:down` 即清除。
- [贊助攔截不驗證綠界接受表單] → 檢查碼的正確性已有後端單元測試（`backend/internal/service/payment/`）；綠界開通後另開 issue 補實際導向。
- [只在本機執行，CI 不會擋回歸] → 見待確認問題；若之後接 CI，因所有金鑰都是公開測試值，不需要新增 secret。
- [後端 compose 檔命中高風險樣式] → 整個變更判定高風險，合併前由 user 看 diff；compose 檔只用於 e2e，不被 CD 引用。

## Migration Plan

不需要部署：沒有改到正式環境會跑的程式碼、映像內容（e2e 檔案經 `.dockerignore` 排除）或環境變數。回滾即 revert。

## 待確認

- 是否在本 issue 把 e2e 接進 Woodpecker CI（新增 `.woodpecker/ci-e2e.yaml` 與必要 check）。本提案預設**不接**，理由：issue 的驗證條件是「CI 或本機」擇一；`.woodpecker/` 不在任何開發 Agent 的寫入範圍；新 workflow 會讓每個 PR 多跑一段需要外部網路的流程，且要改 branch protection 才會擋合併。
