# Design：資安基礎補強與 Cloudflare Turnstile（SDP-190）

動機與範圍見 `proposal.md`；外部可觀察的行為以 `specs/` 為準，API 契約見 `openapi.yaml`。本檔只寫怎麼做。

## Context

- 後端 Gin 全域 middleware 依序為 `Recovery → RequestLogger → ErrorHandler → CORS`（`backend/internal/router/router.go`）。controller 與 middleware 出錯時只呼叫 `c.Error(appErr)` 再 `return`／`Abort()`，**真正的錯誤回應由外層 `ErrorHandler` 在 `c.Next()` 之後寫出**。所以內層 middleware 在 `c.Next()` 之後讀 `c.Writer.Status()` 會拿到預設的 200，不是最後的狀態碼。這點決定了稽核與登入防護怎麼判斷結果（見決策 D3）。
- 公開寫入端點 `POST /comments`、`/payments` 已掛 `middleware.OptionalAuth`，service 依 `asAdmin` 略過功能開關（SDP-149 管理員預覽）。
- 功能開關登記表在 `service/feature_service.go`，啟動時 `EnsureDefaults` 只補缺少的 key，新增 key 不影響既有值。
- model 以 `init()` 呼叫 `model.Register` 加入 AutoMigrate，新增資料表**不必改** `internal/database/`。
- 部署：後端容器不對外開埠，只接在 Docker 網路上，由 mygo 的 Nginx 經 `mygo-edge` 網路轉送，Nginx 會設 `X-Forwarded-For $proxy_add_x_forwarded_for` 與 `X-Real-IP`（`deploy/edge/api*.conf.template`）。Production 前台以 `API_BASE_URL` 跨網域呼叫 API；Staging 前台由 Nginx 把 `/api/` 同源轉送到後端。
- 前端 API 位址在執行期由 `/runtime-config.js` 注入，同一映像用於 Staging 與 Production。`next.config.mjs` 的 `headers()` 在建置時就固定，拿不到執行期的 `API_BASE_URL`。
- Next.js 16 以根目錄的 `proxy.js` 取代 `middleware.js`。

## Goals / Non-Goals

**Goals：**

- 每一道防線都能用單元測試驗證，且預設設定在本機與 Staging 不必改任何 `.env` 就能運作。
- Turnstile 預設停用，合併後不會因為沒設 site key／secret 而擋住任何表單。

**Non-Goals：**

- 多實例共享的限流（目前 Production 只有一個 api 容器，計數放記憶體即可）。
- 以帳號為單位的封鎖：只有一個管理員帳號，以帳號封鎖會讓攻擊者把管理員鎖在門外。
- 稽核紀錄的查詢介面、保存期限與匯出。

## 資料流

```mermaid
flowchart LR
    %% 宣告區
    Browser(["瀏覽器"])
    Nginx("Nginx 反向代理")
    subgraph Global["全域 middleware"]
        SecHeaders("安全標頭")
        Cors("CORS 白名單")
    end
    subgraph PublicWrite["公開寫入路由"]
        Limit("IP 限流")
        Guard("登入失敗封鎖")
        OptAuth("OptionalAuth")
        Turnstile("Turnstile 驗證")
    end
    subgraph AdminWrite["管理員寫入路由"]
        AdminAudit("稽核")
        AdminAuth("Auth")
    end
    LoginAudit("登入稽核")
    Controller("controller 與 service")
    Siteverify(["Cloudflare siteverify"])
    BusinessDb[("業務資料表")]
    AuditDb[("audit_logs")]
    FeatureDb[("feature_flags")]

    %% 連線區
    Browser ==> Nginx
    Nginx ==> SecHeaders
    SecHeaders ==> Cors
    Cors ==> Limit
    Cors --> LoginAudit
    LoginAudit --> Limit
    Limit ==> Guard
    Guard ==> OptAuth
    OptAuth ==> Turnstile
    Turnstile ==> Controller
    Turnstile -.-> FeatureDb
    Turnstile -.-> Siteverify
    Cors --> AdminAudit
    AdminAudit --> AdminAuth
    AdminAuth --> Controller
    Controller ==> BusinessDb
    LoginAudit -.-> AuditDb
    AdminAudit -.-> AuditDb
```

- 公開寫入路由的實際組合：
  - `POST /auth/login`：登入稽核 → IP 限流 → 登入失敗封鎖 → Turnstile → controller（不掛 OptionalAuth，沒有管理員預覽）。
  - `POST /comments`、`POST /payments`：IP 限流 → OptionalAuth → Turnstile → controller（不掛登入稽核與登入失敗封鎖）。
- 用戶端 IP 一律取 `c.ClientIP()`，由 `engine.SetTrustedProxies` 決定可信的轉送標頭。
- 依據：`backend/internal/router/router.go`、`backend/internal/middleware/`。

## 前後端互動：開關啟用時張貼留言

```mermaid
sequenceDiagram
    participant User as 瀏覽者
    participant Front as 前台
    participant CF as Turnstile
    participant Api as 後端
    participant Verify as siteverify

    Front->>Api: GET /runtime-config.js 與 /features
    Api-->>Front: turnstile 為 true、site key
    Front->>CF: 載入 api.js 並渲染元件
    User->>CF: 完成驗證
    CF-->>Front: token
    User->>Front: 按送出留言
    Front->>Api: POST /comments 帶 X-Turnstile-Token
    Note over Api: IP 限流，超過回 429
    Api->>Verify: secret、token、用戶端 IP
    alt 驗證成功
        Verify-->>Api: success true
        Api-->>Front: 201 pending 留言
    else 驗證失敗
        Verify-->>Api: success false
        Api-->>Front: 403 TURNSTILE_FAILED
    else 逾時或未設 secret
        Api-->>Front: 503 TURNSTILE_UNAVAILABLE
    end
    Front->>CF: 重設元件
```

- `/runtime-config.js` 由**前端伺服器**產生，`/features` 由後端提供，圖中合併成一步。
- 後台登入、贊助付款的時序相同，差別只在端點；登入另有「登入失敗封鎖」。
- 依據：`frontend/app/runtime-config.js/route.js`、`frontend/store/lake-context.jsx`、`backend/internal/controller/comment_controller.go`。

## Turnstile 判斷

```mermaid
flowchart TD
    %% 宣告區
    Start(["請求進入"])
    ReadFlag{"讀取開關成功？"}
    Fail500(["500"])
    FlagOn{"turnstile 啟用？"}
    IsAdmin{"有效管理員且帶 token？"}
    HasToken{"帶 token？"}
    Reject403Missing(["403 TURNSTILE_FAILED"])
    HasSecret{"有設 secret？"}
    Unavailable503(["503 TURNSTILE_UNAVAILABLE"])
    CallVerify{"siteverify 結果"}
    Reject403Invalid(["403 TURNSTILE_FAILED"])
    Pass(["放行到 controller"])

    %% 連線區
    Start ==> ReadFlag
    ReadFlag -- "否" --> Fail500
    ReadFlag == "是" ==> FlagOn
    FlagOn -- "否" --> IsAdmin
    IsAdmin -- "否" --> Pass
    IsAdmin -- "是" --> HasSecret
    FlagOn == "是" ==> HasToken
    HasToken -- "否" --> Reject403Missing
    HasToken == "是" ==> HasSecret
    HasSecret -- "否" --> Unavailable503
    HasSecret == "是" ==> CallVerify
    CallVerify -- "逾時或連線失敗" --> Unavailable503
    CallVerify -- "success false" --> Reject403Invalid
    CallVerify == "success true" ==> Pass
```

- siteverify 逾時 5 秒；`POST /auth/login` 沒掛 OptionalAuth，「有效管理員」一律為否。
- 依據：`backend/internal/middleware/turnstile.go`（新增）。

## 稽核資料表

```mermaid
erDiagram
    audit_logs {
        bigint id PK
        timestamptz created_at "索引"
        varchar actor "64，可空字串"
        varchar action "64，索引"
        varchar target "128，可空字串"
        varchar result "16：success、failure、blocked"
        int status_code
        varchar ip "64"
        varchar user_agent "512，超過截斷"
    }
```

- 只新增、不更新、不軟刪除（不嵌 `model.Base`，沒有 `updated_at`、`deleted_at`）。
- 依據：`backend/internal/model/audit_log.go`（新增）。

## Decisions

### D1：信任代理用環境變數，預設信任私有網段

`TRUSTED_PROXIES` 預設 `127.0.0.1/8, ::1/128, 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16`。後端容器不對外開埠，能直接連到它的只有同主機 Docker 網路上的容器（Nginx 與 mygo 的服務），所以信任私有網段不會讓外部偽造 IP；Gin 會從 `X-Forwarded-For` 右側往左跳過信任位址，取第一個非信任位址，用戶端自己塞在左側的值會被忽略。設定在 `config.Load()` 解析，無法解析就 fail-fast。

- 替代方案：寫死 Nginx 容器 IP。Docker 網路的 IP 會變，不可行。
- 替代方案：只信任 `X-Real-IP`。Gin 的 `RemoteIPHeaders` 保持預設（`X-Forwarded-For`、`X-Real-IP`）即可。

### D2：限流以記憶體內固定視窗計數

新增 `internal/pkg/ratelimit`：`Limiter{limit, window}`，以 key（IP）保存「視窗起點與次數」，`Allow(key, now) (ok bool, retryAfter time.Duration)`，以 `sync.Mutex` 保護；每過一個視窗就清掉已過期的 key，避免記憶體無限成長。時間來源可注入，供測試。不新增第三方套件。

- 登入失敗封鎖另寫 `LoginGuard`：記錄每個 IP 的「第一次失敗時間、失敗次數、封鎖到期時間」，同樣可注入時間。
- 替代方案：`golang.org/x/time/rate` token bucket。要新增依賴，且「N 分鐘內 M 次」的固定視窗語意比較好對照規格與測試。
- 替代方案：Redis。目前單一容器，不值得多一個服務。

### D3：middleware 以 `c.Errors` 推算最終狀態碼

稽核（D5）與登入失敗封鎖都需要知道請求最終的狀態碼，但錯誤回應由外層 `ErrorHandler` 寫出（見 Context）。在 `middleware/status.go` 新增 `finalStatus(c)`：`c.Writer.Written()` 為真就用 `c.Writer.Status()`；否則有 `c.Errors` 時取最後一個錯誤的 `AppError.Status`，不是 `AppError` 則為 500；兩者都沒有時用 `c.Writer.Status()`。限流、Turnstile 擋下時也一樣以 `c.Error(appErr)` 加 `c.Abort()` 回應，維持統一錯誤格式由 `ErrorHandler` 輸出。

- 替代方案：把稽核掛在 `ErrorHandler` 外層。全域 middleware 不知道哪些路由要稽核，判斷會散在一個大 switch 裡。

### D4：Turnstile 以 header 傳 token、以 middleware 驗證

token 放請求標頭 `X-Turnstile-Token`，不放 body：三個端點的 request schema 都不用改，middleware 也不必讀 body。驗證用戶端放 `internal/service/turnstile`：`Verifier` 介面 `Verify(ctx, token, remoteIP) error`，實作以 `net/http` POST `application/x-www-form-urlencoded` 到 `https://challenges.cloudflare.com/turnstile/v0/siteverify`，逾時 5 秒，siteverify URL 可注入供 `httptest` 測試。secret 為空時回「未設定」錯誤，由 middleware 轉成 503。

- 前端 site key 走 `/runtime-config.js`（`TURNSTILE_SITE_KEY`），不用 `NEXT_PUBLIC_*`：沿用 SDP 既有「同一映像、執行期注入」的做法。
- 開關啟用時，`turnstile` middleware 排在 controller 前面，所以「`turnstile` 啟用、`guestbook` 停用、沒帶 token」會先回 `TURNSTILE_FAILED` 而不是 `FEATURE_DISABLED`。兩者都是 403、都不建立留言，可接受。
- 不驗證 siteverify 回應的 `hostname`／`action`：Cloudflare 後台的 widget 已限制允許主機，本次不加。

### D5：稽核以兩個 middleware 掛在路由上

- 管理員路由群組改為 `admin.Use(middleware.Audit(auditSvc), middleware.Auth(authSvc))`：稽核排在 Auth 前面，401 的嘗試也記得到；只處理非 GET 請求；動作名稱由 `method + c.FullPath()` 查表（見 `specs/audit-log`），查不到就用 `method + " " + FullPath`；目標取 `c.Param("id")`，沒有再取 `c.Param("key")`。
- 登入路由掛 `middleware.LoginAudit(auditSvc)`，動作固定 `auth.login`。操作者由 `AuthController.Login` 在綁定 body 後以 `c.Set(middleware.ContextKeyAuditActor, req.Username)` 放進 context，middleware 在 `c.Next()` 之後讀取並截斷為 64 字元。
- 寫入在 `c.Next()` 之後同步進行，失敗只寫 zap 錯誤日誌。
- 分層：`model.AuditLog` → `repository.AuditRepository.Create` → `service.AuditService.Record(entry)`；service 負責截斷與 result 對應。

### D6：CORS 白名單在後端，安全標頭兩端各自加

- 後端 `middleware.CORS(origins []string)`：Origin 在清單內才回 `Access-Control-Allow-Origin: <Origin>` 與 `Vary: Origin`；`Access-Control-Allow-Headers` 加上 `X-Turnstile-Token`；`OPTIONS` 一律 204。
- 後端 `middleware.SecurityHeaders()` 排在 CORS 前面；`/swagger/` 開頭的路徑不加 `default-src 'none'` 的 CSP，否則 Swagger UI 的腳本會被擋。
- HSTS 不加 `includeSubDomains`、不加 `preload`：同一主網域下還有 mygo 等其他站台，不在本專案控制範圍。
- 前端：`next.config.mjs` 設 `poweredByHeader: false`，`headers()` 對 `/:path*` 加 HSTS、nosniff、`X-Frame-Options`、`Referrer-Policy`；CSP 需要執行期的 API origin，改由 `proxy.js` 在每個頁面請求呼叫 `lib/security-headers.mjs` 的 `buildCsp({ apiBaseUrl, dev })` 產生。`apiBaseUrl` 以 `resolveApiBaseUrl(process.env.API_BASE_URL, process.env.NEXT_PUBLIC_API_BASE_URL)` 取得後轉成 origin。`proxy.js` 的 matcher 排除 `_next/static`、`_next/image` 與 `assets/`。
- `script-src` 保留 `'unsafe-inline'`：Next.js 會輸出內嵌的 hydration 腳本，改用 nonce 會讓所有頁面變成動態渲染，留待後續 issue。

### D7：前端 Turnstile 元件

- `lib/turnstile.mjs`（純函式，可單元測試）：`TURNSTILE_HEADER = "X-Turnstile-Token"`、`turnstileHeaders(token)`（token 為空回 `{}`）、`normalizeSiteKey(value)`。
- `components/turnstile-widget.jsx`：props `{ onToken, resetKey }`，以 `FeatureGate flag={FEATURES.TURNSTILE}` 包住；需要顯示時才以 `next/script` 載入 `https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit`，用 `window.turnstile.render` 渲染，`resetKey` 變動時呼叫 `turnstile.reset`；沒有 site key 時顯示「機器人驗證未設定」。
- 表單取得「元件是否顯示」以決定送出按鈕狀態：沿用 `gateMode(features, FEATURES.TURNSTILE, adminPreview)`，結果不是 `hide` 且還沒拿到 token 時停用按鈕。
- `lib/api.js` 的 `request` 新增第四個參數 `extraHeaders`，`apiPost(path, body, extraHeaders)`；`lake-context` 的 `login`、`postComment`、`createPayment` 多收一個 `turnstileToken`，轉成標頭送出。
- `runtime-config`：`renderRuntimeConfigScript(apiBaseUrl, turnstileSiteKey)` 輸出 `{ apiBaseUrl, turnstileSiteKey }`；route 讀 `process.env.TURNSTILE_SITE_KEY`。
- 後台登入頁沒有管理員預覽（還沒登入），只有「啟用顯示、停用隱藏」兩種狀態。

## Risks / Trade-offs

- [`turnstile` 啟用後 secret 或 site key 設錯，管理員也登不進後台，無法關掉開關] → 啟用前先以管理員預覽在留言板試送一次（預覽會實際呼叫 siteverify），確認通過再啟用；萬一鎖住，在資料庫執行 `UPDATE feature_flags SET enabled = false WHERE key = 'turnstile';` 復原。此步驟寫進 `backend/README.md`。
- [Production 部署前沒設 `CORS_ALLOWED_ORIGINS`，前台所有 API 呼叫被瀏覽器擋下] → proposal「部署前置」列為必設；後端啟動時若清單只有預設的 localhost 且 `GIN_MODE=release`，寫一筆 warn 日誌提醒。
- [限流計數放記憶體，重啟歸零，多實例時各算各的] → 目前單一容器可接受；設計已把限流器抽成介面，之後要換 Redis 只改實作。
- [登入失敗封鎖以 IP 計算，分散 IP 的攻擊擋不住] → 搭配 Turnstile 與每 IP 每分鐘 10 次的上限；以帳號封鎖會造成管理員被鎖的阻斷攻擊，不採用。
- [失敗登入的稽核紀錄會保存嘗試的帳號，若使用者把密碼誤打在帳號欄就會被記錄] → 帳號截斷為 64 字元；稽核表只有資料庫可讀，沒有對外 API。
- [CSP 擋掉現有資源，前台壞掉] → `img-src` 放行 `https:` 與 `data:`，`style-src` 放行 `'unsafe-inline'`；執行驗證以截圖以外的指令檢查標頭，Akafuku 與 user 在 Staging 實測頁面。
- [`next/font/google` 在建置時下載字型並自架] → `font-src 'self' data:` 足夠，不必放行 Google Fonts 網域。

## Migration Plan

1. 合併後 Staging 自動部署：`audit_logs` 由 AutoMigrate 建立，`turnstile` 開關以停用補上。Staging 前台同源，不需要 CORS 設定。
2. Production 部署（在 Woodpecker 手動按 Deploy）**前**，user 在後端 Production `.env` 加 `CORS_ALLOWED_ORIGINS=<前台正式網址>`。
3. 要啟用 Turnstile 時：在 Cloudflare 建 widget → 後端 `.env` 設 `TURNSTILE_SECRET_KEY`、前端 `.env` 設 `TURNSTILE_SITE_KEY` 並重啟 → 管理員預覽試送 → 後台啟用 `turnstile`。
4. 回滾：回到前一版映像即可；`audit_logs` 表留著不影響舊版。

## 執行驗證觀察點

指令在 worktree 根目錄執行，沿用 CLAUDE.md「## 執行驗證」的啟動方式（後端 18080、前端 3100，本機 compose 的管理員帳密為 `admin`／`admin1234`，`TURNSTILE_SECRET_KEY` 未設）。**請依序執行**：限流與登入封鎖會用掉同一 IP 的次數，順序打亂會讓後面的觀察點拿到 429。下面以 `DC='docker compose -f backend/docker-compose.yml -p ld-check-sdp-190-security-baseline'` 簡寫資料庫指令。

1. `curl -s -D - -o /dev/null -H 'Origin: http://localhost:3100' localhost:18080/api/v1/articles | grep -i '^access-control-allow-origin'` → `Access-Control-Allow-Origin: http://localhost:3100`
2. `curl -s -D - -o /dev/null -H 'Origin: https://evil.example' localhost:18080/api/v1/articles | grep -ci '^access-control-allow-origin'` → `0`
3. `curl -s -D - -o /dev/null localhost:18080/api/v1/articles | grep -iE '^(x-content-type-options|x-frame-options|strict-transport-security|content-security-policy):' | wc -l` → `4`
4. `curl -s localhost:18080/api/v1/features | jq '.data.turnstile'` → `false`
5. `TOKEN=$(curl -s -X POST -H 'Content-Type: application/json' -d '{"username":"admin","password":"admin1234"}' localhost:18080/api/v1/auth/login | jq -r .data.token); curl -s -X PUT -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"enabled":true}' localhost:18080/api/v1/features/turnstile | jq -r .data.enabled` → `true`
6. `curl -s -X POST -H 'Content-Type: application/json' -d '{"name":"t","text":"hi","articleId":""}' localhost:18080/api/v1/comments | jq -r .code` → `TURNSTILE_FAILED`
7. `curl -s -X POST -H 'Content-Type: application/json' -H 'X-Turnstile-Token: dummy' -d '{"name":"t","text":"hi","articleId":""}' localhost:18080/api/v1/comments | jq -r .code` → `TURNSTILE_UNAVAILABLE`
8. `curl -s -X PUT -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"enabled":false}' localhost:18080/api/v1/features/turnstile | jq -r .data.enabled` → `false`（`$TOKEN` 沿用第 5 點）
9. `curl -s -X POST -H 'Content-Type: application/json' -d '{"name":"123456789012345678901","text":"hi","articleId":""}' localhost:18080/api/v1/comments | jq -r .code` → `BAD_REQUEST`
10. `for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' -X POST -H 'Content-Type: application/json' -d '{"name":"t","text":"hi","articleId":""}' localhost:18080/api/v1/comments; done | tail -1` → `429`
11. `for i in 1 2 3 4 5 6; do curl -s -o /dev/null -w '%{http_code}\n' -X POST -H 'Content-Type: application/json' -d '{"username":"admin","password":"wrong"}' localhost:18080/api/v1/auth/login; done | tr '\n' ' '` → `401 401 401 401 401 429 `
12. `$DC exec -T db psql -U littleduck -d littleduck -tAc "select string_agg(distinct action||':'||result, ',' order by action||':'||result) from audit_logs"` → `auth.login:blocked,auth.login:failure,auth.login:success,feature.update:success`
13. `$DC exec -T db psql -U littleduck -d littleduck -tAc "select count(*) from audit_logs where ip = '' or user_agent = '' or actor like '%admin1234%' or actor like '%wrong%'"` → `0`
14. `curl -s -D - -o /dev/null localhost:3100/ | grep -ci '^x-powered-by'` → `0`
15. `curl -s -D - -o /dev/null localhost:3100/ | grep -i '^content-security-policy'` → 含 `frame-ancestors 'none'`、`https://challenges.cloudflare.com` 與 `connect-src 'self' http://localhost:8080`
16. `curl -s -D - -o /dev/null localhost:3100/ | grep -ciE '^(strict-transport-security|x-content-type-options|x-frame-options):'` → `3`
17. `curl -s localhost:3100/runtime-config.js` → 含 `"turnstileSiteKey":null`

第 5、8 點的登入成功與 `feature.update` 會在第 12 點的稽核結果出現；第 11 點的第 6 次是封鎖（`blocked`）。Turnstile 元件的畫面需要真的 site key，本機不截圖；由 user 在 Staging 設好金鑰後以管理員預覽實測（列於 issue 的「驗證」）。

## 變異測試目標

本專案尚未設定變異測試指令，integrator 會記為略過；以下仍標出本次的關鍵邏輯：

| 目標 | 理由 | 對應任務 |
|------|------|----------|
| `backend/internal/pkg/ratelimit/` | 視窗邊界、計數與過期清除 | 2.2 |
| `backend/internal/middleware/login_guard.go` | 失敗次數門檻、封鎖期、成功清除 | 2.3 |
| `backend/internal/middleware/turnstile.go` | 開關、管理員預覽、fail-closed 的分支 | 3.3 |
| `backend/internal/middleware/status.go`（`finalStatus`） | 稽核與登入封鎖都靠它判斷結果 | 2.1 |
| `backend/internal/middleware/audit.go` | 結果判定、動作對應、不記機密 | 4.3 |
| `backend/internal/middleware/middleware.go` 的 `CORS` | 白名單比對 | 1.3 |
| `frontend/lib/security-headers.mjs` | CSP 組成與 API origin 解析 | 6.1 |
