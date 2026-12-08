<!-- backend/README.md -->
<!-- 後端專案說明：架構、環境變數、啟動方式與 Swagger 文件產生流程 -->

# LittleDuck Backend

LittleDuck 個人網站後端 RESTful API，使用 Go（Gin + GORM）+ PostgreSQL。

## 技術棧

- **Go 1.26** / **Gin**（HTTP 框架）/ **GORM**（ORM, PostgreSQL driver）
- **zap** 結構化日誌（dev 彩色 console / release JSON，相容 GCP Cloud Logging）
- **swaggo** 自動產生 Swagger 文件
- **Docker** multi-stage 建置 + docker-compose 本機環境

## 架構

分層架構，依賴方向單向：`controller → service → repository → model`，service 與 repository 皆以 interface 定義，方便單元測試 mock 替換。

```
backend/
├── cmd/server/main.go       # 進入點：config → logger → db → router → 啟動
├── internal/
│   ├── config/              # 環境變數組態（os.Getenv 集中封裝，缺必要變數 fail-fast）
│   ├── router/              # Gin engine、middleware 掛載、路由註冊、/swagger
│   ├── middleware/          # request logger、recovery、error handler、CORS
│   ├── controller/          # HTTP 層：health、auth、article、comment、setting、stat、donation、payment
│   ├── service/             # 業務邏輯（含 auth/ JWT 與 payment/ 綠界骨架）
│   ├── repository/          # GORM 資料存取
│   ├── model/               # GORM model + AutoMigrate 註冊機制
│   ├── seed/                # 啟動種子資料（各表為空時以前端既有內容初始化）
│   ├── database/            # DB 連線（重試策略）與 AutoMigrate
│   └── pkg/
│       ├── apperror/        # AppError（code、status、message、wrapped err）
│       ├── logger/          # zap 初始化
│       └── response/        # 統一 JSON envelope {code, message, data}
├── docs/                    # swag init 產物（勿手動編輯）
├── Dockerfile / docker-compose.yml / Makefile / .env.example
```

錯誤處理：controller 以 `c.Error(err)` 將錯誤交給 error-handling middleware，`AppError` 依其狀態碼回應統一格式 `{code, message}`；未知錯誤一律回 500 且不洩漏內部細節；panic 由 recovery middleware 攔截（500 + stack 寫入日誌）。

## 環境變數

組態一律來自環境變數（見 `.env.example`）：

| 變數 | 必要 | 預設 | 說明 |
|---|---|---|---|
| `PORT` | — | `8080` | HTTP 監聽埠 |
| `GIN_MODE` | — | `debug` | `debug` / `release` / `test` |
| `DB_HOST` | ✅ | — | PostgreSQL 主機 |
| `DB_PORT` | — | `5432` | PostgreSQL 埠 |
| `DB_USER` | ✅ | — | 資料庫使用者 |
| `DB_PASSWORD` | ✅ | — | 資料庫密碼 |
| `DB_NAME` | ✅ | — | 資料庫名稱 |
| `DB_SSLMODE` | — | `disable` | `disable` / `require` / `verify-full` |
| `LOG_LEVEL` | — | `info` | `debug` / `info` / `warn` / `error` |
| `ADMIN_USERNAME` | ✅ | — | 後台單一管理員帳號 |
| `ADMIN_PASSWORD` | ✅ | — | 後台單一管理員密碼 |
| `JWT_SECRET` | ✅ | — | JWT HS256 簽章秘鑰 |
| `JWT_TTL` | ✅ | — | JWT 有效期（Go duration 如 `2h`，或純數字＝秒）；建議 `2h`，release 模式超過 `12h` 時啟動會寫一筆 `jwt_ttl` 警告 |
| `SWAGGER_ENABLED` | — | release 為 `false`、其餘為 `true` | 是否掛載 `/swagger/*any`；只接受 `true` / `false`，其他值啟動失敗。Production 不要設 `true` |
| `ECPAY_MERCHANT_ID` | — | — | 綠界商店代號；設定不完整時建立付款回 503 `PAYMENT_UNAVAILABLE`（服務照常啟動） |
| `ECPAY_HASH_KEY` | — | — | 綠界 HashKey；同上 |
| `ECPAY_HASH_IV` | — | — | 綠界 HashIV；同上 |
| `ECPAY_ENV` | — | `stage` | 綠界環境：`stage` / `production`（只有 `production` 送往正式環境，其餘一律測試環境） |
| `ECPAY_RETURN_URL` | — | — | 綠界 server-to-server 付款結果通知網址（需為綠界可連線的對外網址，如 `https://<api 主機>/api/v1/payments/ecpay/callback`）；設定不完整時建立付款回 503 |
| `ECPAY_CLIENT_BACK_URL` | — | — | 付款後導回前台的網址（如 `https://<web 主機>/sponsor/result`），後端會附上 `?trade_no=<交易編號>`；設定不完整時建立付款回 503 |
| `CORS_ALLOWED_ORIGINS` | — | `http://localhost:3000,http://localhost:3100` | CORS 白名單，逗號分隔（去空白與結尾斜線）。**Production 部署前必設為前台正式網址**；`GIN_MODE=release` 仍是預設清單時啟動寫一筆 warn 日誌 |
| `TRUSTED_PROXIES` | — | `127.0.0.1/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16` | 信任的反向代理 IP／CIDR，逗號分隔；只有這些連線端才採用 `X-Forwarded-For`／`X-Real-IP` 決定用戶端 IP；無法解析時啟動失敗 |
| `TURNSTILE_SECRET_KEY` | — | — | Cloudflare Turnstile 伺服器端 secret；未設時開關 `turnstile` 啟用後相關端點回 503 `TURNSTILE_UNAVAILABLE` |

綠界的正式特店代號、HashKey、HashIV 與 Staging／Production 的對外網址**只放各環境部署時的 `.env`**，不寫進版控；`docker-compose.yml` 預設值只有綠界官方文件公開的測試特店與本機網址。管理員預覽（帶有效管理員 JWT）建立的是**真實訂單**：連到正式環境時會真的向信用卡扣款，預覽請在 stage 環境進行。

缺少必要變數時服務啟動即失敗（fail-fast）並列出全部缺漏項。

## 資安防護與 Cloudflare Turnstile

- **CORS 白名單**：只對 `CORS_ALLOWED_ORIGINS` 內的 Origin 回 `Access-Control-Allow-Origin`（回該 Origin，不回 `*`）。**Production 部署前必須設定**，否則前台跨網域的 API 呼叫會被瀏覽器擋下。
- **用戶端 IP**：只有直接連線端在 `TRUSTED_PROXIES` 內才採用 `X-Forwarded-For`／`X-Real-IP`（從右側起取第一個非信任位址）。限流、登入防護與稽核都用這個 IP。
- **限流**（依 IP，固定視窗、放記憶體，重啟歸零）：`POST /auth/login` 每分鐘 10 次、`POST /comments` 每 10 分鐘 5 次、`POST /payments` 每 10 分鐘 10 次；超過回 429 `RATE_LIMITED` 並帶 `Retry-After`。
- **登入暴力破解防護**：同一 IP 15 分鐘內 5 次 401 就封鎖 15 分鐘（封鎖期間回 429，不比對帳密）；登入成功清除計數。
- **稽核紀錄**：登入嘗試與管理員的寫入／刪除寫入資料表 `audit_logs`（只新增，不含密碼、JWT、Turnstile token）；沒有對外查詢 API，用資料庫查詢。
- **安全標頭**：所有回應帶 `X-Content-Type-Options`、`X-Frame-Options`、`Referrer-Policy`、`Strict-Transport-Security`；`/swagger/` 以外另帶 `Content-Security-Policy`。

### Turnstile 啟用步驟

功能開關 `turnstile` 預設**停用**。啟用順序如下，請勿跳步：

1. 在 Cloudflare 建立 Turnstile widget，取得 site key 與 secret key。
2. 後端 `.env` 設 `TURNSTILE_SECRET_KEY`，前端 `.env` 設 `TURNSTILE_SITE_KEY`，重啟兩端。
3. 以管理員登入後台，在前台（同一分頁）以**管理員預覽**到留言板試送一則留言；預覽會實際呼叫 siteverify，通過才代表金鑰正確（預覽送出的資料會寫進真實資料庫，試用後自行清理）。
4. 到後台「功能開關」啟用 `turnstile`。

啟用後 `POST /auth/login`、`/comments`、`/payments` 需帶 `X-Turnstile-Token`：缺少或驗證失敗回 403 `TURNSTILE_FAILED`；secret 未設定、siteverify 逾時或無法連線回 503 `TURNSTILE_UNAVAILABLE`（fail-closed）。

### 被鎖在後台外的復原

若金鑰設錯就啟用，`turnstile` 啟用後連管理員也無法登入關掉開關。直接在資料庫停用即可（立即生效，不必重啟）：

```sql
UPDATE feature_flags SET enabled = false WHERE key = 'turnstile';
```

本機 compose 範例：`docker compose exec db psql -U littleduck -d littleduck -c "UPDATE feature_flags SET enabled = false WHERE key = 'turnstile';"`

## 啟動方式

### 本機開發

```bash
cp .env.example .env        # 填入實際值
set -a && source .env && set +a
go run ./cmd/server          # 或 make run
```

### Docker Compose（api + PostgreSQL 16）

```bash
# 管理員密碼沒有預設值：先在 backend/.env 或環境變數提供 ADMIN_PASSWORD，否則 compose 直接失敗
ADMIN_PASSWORD=<密碼> docker compose up --build
# 要看 Swagger UI 時另加 SWAGGER_ENABLED=true（compose 為 release 模式，預設不掛載）
```

啟動後：

- 健康檢查：<http://localhost:8080/health>（含 DB ping 狀態）
- Swagger UI：<http://localhost:8080/swagger/index.html>（需 `SWAGGER_ENABLED=true`，未設定時回 404）
- 範例端點：`GET /api/v1/articles`

## e2e 測試環境

`docker-compose.e2e.yml` 是給前端 Playwright e2e 用的後端環境，只供本機使用，**不被 CD 引用**，也不可用於 Staging／Production。檔內金鑰皆為 Cloudflare Turnstile 與綠界官方公開的測試值。

| 服務 | 主機埠 | 說明 |
|------|--------|------|
| `api` | 18090 | `TURNSTILE_SECRET_KEY` 為固定通過的測試 secret（`1x0000000000000000000000000000000AA`），管理員 `admin`／`admin1234` |
| `api-ts-fail` | 18091 | 與 `api` 相同，但 secret 為固定失敗的測試 secret（`2x0000000000000000000000000000000AA`），用來驗證「機器人驗證未通過」；等 `api` healthy 後才啟動 |
| `db` | 不對外 | PostgreSQL 16，資料放 tmpfs，拆除後全清；兩個 api 共用，所以功能開關狀態一致 |

```bash
# 在 repo（或 worktree）根目錄
docker compose -f backend/docker-compose.e2e.yml -p ld-e2e up -d --build --wait   # 啟動
docker compose -f backend/docker-compose.e2e.yml -p ld-e2e down -v                # 拆除
```

- 埠（18090／18091）與專案名稱（`ld-e2e`）都不同於執行驗證環境（18080、`ld-check-*`），兩者可同時存在。
- 不設 `TRUSTED_PROXIES`，沿用預設私有網段；Docker 閘道屬信任範圍，e2e 才能以 `X-Forwarded-For` 為每個測試模擬獨立的用戶端 IP，不必放寬限流。
- 測試 secret 只接受 dummy token（`XXXX.DUMMY.TOKEN.XXXX`）；Turnstile 驗證會連外到 Cloudflare，需要網路。

## 測試

```bash
go test ./...                # 或 make test
```

測試遵循 AAA 模式（Arrange-Act-Assert），tests 與 src 互為鏡像（`*_test.go` 與被測檔同套件同目錄）。

## Swagger 文件產生流程

端點以 [swaggo](https://github.com/swaggo/swag) 宣告式註解描述（見各 controller），修改註解後重新產生：

```bash
make swag                    # 等同 swag init -g cmd/server/main.go -o docs
```

需先安裝 swag CLI：`go install github.com/swaggo/swag/cmd/swag@latest`。
`make build` 會先執行 `swag` 再編譯，確保文件與程式碼同步。

## API 端點

端點分公開與受保護兩群；受保護端點需於 `Authorization: Bearer <jwt>` 帶有效權杖（由 `POST /auth/login` 取得）。

| Method | Path | 存取 | 說明 |
|---|---|---|---|
| GET | `/health` | 公開 | 健康檢查（含 DB 狀態） |
| POST | `/api/v1/auth/login` | 公開 | 後台登入，回 `{token, expires_at}` |
| GET | `/api/v1/articles` | 公開 | 文章列表（僅已發布） |
| GET | `/api/v1/articles/:id` | 公開 | 讀取單篇文章（不存在回 404） |
| GET | `/api/v1/comments` | 公開 | 可見留言列表（可用 `?articleId=` 過濾） |
| POST | `/api/v1/comments` | 公開（選用權杖） | 張貼留言（建立為 pending）；對應功能開關停用回 403 `FEATURE_DISABLED`。可選帶管理員 `Authorization: Bearer`，有效時略過開關（管理員預覽），無效或過期視同訪客、不回 401 |
| GET | `/api/v1/features` | 公開 | 功能開關對照表 `{key: boolean}` |
| GET | `/api/v1/settings` | 公開 | 讀取網站設定 |
| POST | `/api/v1/stats/pageview` | 公開 | 回報瀏覽事件（非阻塞，回 204） |
| POST | `/api/v1/payments` | 公開（選用權杖） | 建立贊助付款（金額 10～20000）：新增 `pending` 贊助紀錄並回傳綠界表單網址與欄位。`sponsor` 與 `sponsor_payment` 任一停用回 403 `FEATURE_DISABLED`（有效管理員權杖放行，無效權杖視同訪客）；綠界設定不完整回 503 `PAYMENT_UNAVAILABLE` |
| POST | `/api/v1/payments/ecpay/callback` | 公開 | 綠界付款結果通知（ReturnURL）：驗 CheckMacValue、MerchantID、金額後條件更新狀態；一律 200 `text/plain`（`1|OK` 或 `0|原因`），不受功能開關影響 |
| GET | `/api/v1/payments/:trade_no` | 公開 | 查詢付款狀態（只回 `trade_no`、`amount`、`status`；不存在回 404） |
| GET | `/api/v1/admin/articles` | 🔒 | 後台文章列表（含草稿） |
| POST | `/api/v1/articles` | 🔒 | 建立文章 |
| PUT | `/api/v1/articles/:id` | 🔒 | 修改文章（含發布狀態） |
| DELETE | `/api/v1/articles/:id` | 🔒 | 刪除文章 |
| GET | `/api/v1/admin/comments` | 🔒 | 後台留言列表（全部狀態） |
| PUT | `/api/v1/comments/:id/status` | 🔒 | 變更留言狀態 |
| PUT | `/api/v1/comments/:id/reply` | 🔒 | 回覆留言 |
| PUT | `/api/v1/settings` | 🔒 | 更新網站設定 |
| GET | `/api/v1/admin/features` | 🔒 | 後台功能開關清單（含名稱、說明、狀態） |
| PUT | `/api/v1/features/:key` | 🔒 | 切換功能開關，body `{"enabled": boolean}`（未知 key 404、缺欄位 400） |
| GET | `/api/v1/stats` | 🔒 | 最近 30 天每日 views／visitors |
| GET | `/api/v1/donations` | 🔒 | 贊助紀錄清單（唯讀） |
| GET | `/swagger/*any` | 公開 | Swagger UI（依 `SWAGGER_ENABLED`，未掛載時 404） |

### 功能開關

開關登記表在 `internal/service/feature_service.go`（`sponsor`、`guestbook`、`article_comments`、`sponsor_payment`；`sponsor_payment` 預設停用，贊助視窗需與 `sponsor` 兩者都啟用才對外顯示並可建立付款），啟動 seed 只補缺的 key、不覆寫既有值。新增功能：在登記表加一列、前端以 `FeatureGate` 包住；有公開寫入端點的功能要在 service 層比照 `comment_service.go` 做後端把關。

### 錯誤碼

| code | HTTP | 說明 |
|---|---|---|
| `BAD_REQUEST` | 400 | 請求內容錯誤 |
| `UNAUTHORIZED` | 401 | 缺少或無效的權杖 |
| `FEATURE_DISABLED` | 403 | 功能已被管理員停用（由 `POST /comments`、`POST /payments` 回傳） |
| `NOT_FOUND` | 404 | 資源不存在 |
| `NOT_IMPLEMENTED` | 501 | 尚未實作 |
| `INTERNAL_ERROR` | 500 | 伺服器內部錯誤 |
| `PAYMENT_UNAVAILABLE` | 503 | 綠界金流設定不完整，暫時無法建立付款 |
