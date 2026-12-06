# Proposal：清理 Drone、隱藏 Production swagger、移除預設密碼與縮短 JWT 效期（SDP-215）

## Why

SDP-190 資安補強拆出的收尾項目。CI/CD 已在 SDP-183、SDP-188 換成 Woodpecker，但 repo 與主機還留著 Drone 的設定與部署公鑰。Production 的 `/swagger` 對外公開完整 API 清單。本機 compose 帶預設管理員密碼 `admin1234`。JWT 效期 24 小時，權杖外洩後可用的時間太長，也沒有秘鑰輪替程序。

## What Changes

- **移除 Drone 殘留**（repo）：刪除 `deploy/drone/`、`deploy/edge/drone.conf.template`；`deploy/edge/render.sh` 用法拿掉 `DRONE_HOST`；`deploy/ci/image-ref.sh` 拿掉 `DRONE_COMMIT_SHA` fallback；`docs/deployment-runbook.md` 第 8 節濃縮成歷史紀錄，第 1、2 節的 Drone 並行說明一併整理。
- **移除 `drone-deploy` 公鑰**（主機，合併後維運，手動）：從 `deploy` 帳號的 `authorized_keys` 移除。**執行前要向 user 確認 runbook 第 8 節觀察期已結束（2026-12-07 之後）**。
- **Swagger 預設只在非 release 模式掛載**：新增選填環境變數 `SWAGGER_ENABLED`。未設定時，`GIN_MODE=release` 不掛 `/swagger/*any`（回 404），其他模式照舊掛載；明確設 `true`／`false` 時以設定為準。Production 不設；Staging 設 `SWAGGER_ENABLED=true` 保留（仍在 Basic Auth 後面，user 2026-12-06 決定）。
- **本機 compose 不再有預設管理員密碼**：`backend/docker-compose.yml` 的 `ADMIN_PASSWORD` 改為必填（`${ADMIN_PASSWORD:?…}`），沒設時 `docker compose` 直接失敗並提示從 `backend/.env` 或環境變數提供。
- **縮短 JWT 效期**：`backend/docker-compose.yml` 預設與 `backend/.env.example` 的 `JWT_TTL` 由 `24h` 改為 `2h`（user 2026-12-06 確認）；release 模式下 `JWT_TTL` 超過 12 小時時啟動寫一筆 warn 日誌。Staging、Production 的 `.env` 由合併後的維運任務更新。
- **JWT 秘鑰輪替程序**：runbook 新增一節，寫明產生新秘鑰、更新 `.env`、重啟、驗證，以及輪替後所有現有登入立即失效。
- **前端權杖到期提示**：後台在「帶著權杖的請求收到 401」時登出並在登入畫面顯示「登入已逾期，請重新登入」；登入失敗本身的 401 不顯示這段提示。
- 文件同步：`backend/README.md` 的環境變數表、本機啟動與 Swagger 網址；根目錄 `CLAUDE.md`「## 執行驗證」的後端啟動與停止指令補上 `ADMIN_PASSWORD`；根目錄 `README.md` 的後端快速啟動（`docker compose up --build` 改完後沒帶密碼會失敗，Swagger 網址預設 404，不改就是錯的說明）。

## 範圍外／後續事項

- **Drone 的主機與外部帳號清理另開 issue**：停掉並刪除 `/opt/drone` 與 `/var/cache/drone-trivy`、移除主機上的 `/opt/edge-sites/littleduck-drone.conf` 並 reload Nginx、`certbot delete` 刪 `drone.` 憑證（要在站台移除之後）、刪除 `drone.` DNS 記錄、撤銷 Drone 用的 GitHub OAuth App 與 GHCR PAT。本次 runbook 第 8 節會保留這份清單作為待辦。
- issue 第 5 項（確認舊前端託管平台與四個舊 CI secret 已刪除）由 user 手動完成。

無破壞性 API 變更：沒有新增或修改 API 路徑與欄位；`/swagger/*any` 是文件頁面，不是 API 契約的一部分。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `backend-api-docs`：Swagger UI 改為依 `SWAGGER_ENABLED`／`GIN_MODE` 決定是否掛載，release 預設不公開。
- `admin-auth`：JWT 預設效期縮短、release 模式效期過長要警告；新增秘鑰輪替後既有權杖失效的情境。
- `backend-deployment`：本機 compose 不提供預設管理員密碼，未設定時啟動失敗。
- `frontend-data-layer`：權杖失效導回登入時顯示逾期提示。
- `staging-access`：Staging 帳密的明文只存在 CI secret（Drone 已停用，改為 Woodpecker secret）。

## Impact

預計修改的檔案（供判斷能否與其他 issue 並行）：

| 區域 | 檔案 |
|------|------|
| 後端程式 | `backend/internal/config/config.go`、`backend/internal/config/config_test.go`、`backend/internal/router/router.go`、`backend/internal/router/router_test.go` |
| 後端設定與文件 | `backend/docker-compose.yml`、`backend/.env.example`、`backend/README.md` |
| 部署 | 刪除 `deploy/drone/docker-compose.yml`、`deploy/drone/.env.example`、`deploy/edge/drone.conf.template`；修改 `deploy/edge/render.sh`、`deploy/ci/image-ref.sh` |
| 文件 | `docs/deployment-runbook.md`、根目錄 `README.md`、根目錄 `CLAUDE.md`（「## 執行驗證」啟動指令） |
| 前端 | `frontend/lib/api.js`、`frontend/store/lake-context.jsx`、`frontend/components/admin/admin-shell.jsx`、新增 `frontend/lib/auth-expiry.mjs` 與 `frontend/lib/auth-expiry.test.mjs` |
| 主機（合併後） | Hetzner 主機 `/opt/littleduck-api/.env`、`/opt/littleduck-api-staging/.env`、`/home/deploy/.ssh/authorized_keys` |

- 命中高風險檔案樣式：`deploy/**`、`backend/docker-compose*.yml`、檔名含 `auth`（`frontend/lib/auth-expiry.mjs`）。整體為**高風險**，合併前要 user 回覆「合併」。
- 與其他改到 `backend/internal/router/router.go`、`backend/internal/config/config.go`、`docs/deployment-runbook.md`、`frontend/store/lake-context.jsx` 的 issue 不宜並行。
- `frontend/components/admin/admin-shell.jsx`、`frontend/store/lake-context.jsx` 在 `frontend/design-sync/manifest.json` 有對應的設計檔；之後 `/design-pull` 要保留本次加的逾期提示。
- 開發 Agent 的寫入範圍：`deploy/`、`docs/`、`CLAUDE.md` 已由 user 放寬進「後端子目錄」；根目錄 `README.md`（任務 2.4）不在放寬範圍內，要再放寬或由主對話代改。
