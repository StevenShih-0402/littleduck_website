# Design：清理 Drone、隱藏 Production swagger、移除預設密碼與縮短 JWT 效期（SDP-215）

動機與範圍見 `proposal.md`；外部可觀察的行為以 `specs/` 為準。本次沒有 API 契約變動（`openapi.yaml` 為 `paths: {}`）。本檔只寫怎麼做。

## Context

- **Swagger**：`backend/internal/router/router.go` 最後一行無條件掛 `r.GET("/swagger/*any", …)`。Staging、Production 的 `.env` 與本機 `backend/docker-compose.yml` 都是 `GIN_MODE=release`（runbook 第 2 節），所以「依 `GIN_MODE` 判斷」會同時影響三處。Staging 的 `/swagger/` 目前在 Basic Auth 後面，runbook 第 7 節有教怎麼用它。
- `middleware.SecurityHeaders` 對 `/swagger/` 開頭的路徑不加嚴格 CSP。Swagger 不掛載時這段判斷不會被走到，不必改。
- **組態**：`config.Load` 以 `os.Getenv` 讀值，`JWT_TTL` 必填，`parseJWTTTL` 已拒絕非正值。config 套件沒有 logger；release 模式的設定警告（CORS 未設定）寫在 `router.newEngine`。
- **本機 compose**：`ADMIN_PASSWORD: "${ADMIN_PASSWORD:-admin1234}"`、`JWT_TTL: "${JWT_TTL:-24h}"`。以 `docker compose -f backend/docker-compose.yml` 執行時，compose 的專案目錄是 `backend/`，插值會讀 `backend/.env`（已 gitignore，worktree 內不存在）。
- 根目錄 `CLAUDE.md`「## 執行驗證」的後端啟動指令沒有帶 `ADMIN_PASSWORD`；compose 改成必填後，這行不改會讓 integrator 檢查起不來。
- **前端**：`frontend/lib/api.js` 對任何 401 都 `clearToken()` 並呼叫 `onUnauthorized`，包括登入本身的 401。`lake-context.jsx` 的 handler 只把 `authed` 設成 `false`，`AdminShell` 因此改渲染 `AdminLogin`，沒有任何提示，管理員不知道是權杖到期。
- **Drone**：SDP-183（2026-11-20 合併）換成 Woodpecker，但 Drone 實際停用、webhook 移除是在 SDP-188（2026-11-30 完成）。runbook 第 8 節建議觀察期 7 天，從 2026-11-30 起算到 2026-12-07。
- **維運範圍**：`ops/host-ops.toml` 只登記 `/opt/littleduck-*` 四個部署目錄，`~/.ssh` 在 `deny_paths`；`authorized_keys` 不在網關範圍內，移除 `drone-deploy` 公鑰只能手動。

## Goals / Non-Goals

**Goals：**

- Production 不需要任何新設定就不公開 Swagger（預設安全）。
- 本機開發不會因為忘了設密碼而用弱密碼起服務。
- 縮短效期後，管理員在權杖到期時看得到原因。

**Non-Goals：**

- refresh token、滑動效期：單一管理員、低頻操作，到期重新登入即可。
- 拿掉 `JWT_SECRET` 的本機預設值 `dev-secret-change-me`：issue 沒要求，本機秘鑰外洩不影響正式環境（user 2026-12-06 決定不改）。
- Drone 的主機與外部帳號清理（`/opt/drone`、主機上的 Drone 站台與憑證、`drone.` DNS、OAuth App、GHCR PAT）：user 決定另開 issue，本次只移除 `drone-deploy` 公鑰；見 proposal「範圍外／後續事項」。
- 在本次輪替 Production 的 `JWT_SECRET`：只寫程序，不執行。
- issue 第 5 項（確認舊前端託管平台與四個舊 CI secret 已刪除）由 user 手動完成，不列任務。
- 編輯器的未存變更保護：權杖到期時，debounce 中尚未送出的那一筆變更會因 401 遺失（見風險）。

## 資料流

```mermaid
flowchart TD
    %% 宣告區
    Boot(["服務啟動"])
    ReadEnv("讀 SWAGGER_ENABLED")
    IsSet{"有設定？"}
    IsValid{"true 或 false？"}
    FailFast(["啟動失敗"])
    UseValue("採用設定值")
    IsRelease{"GIN_MODE=release？"}
    DefaultOff("預設不掛載")
    DefaultOn("預設掛載")
    MountDecision{"掛載 Swagger？"}
    Mount(["/swagger 回 Swagger UI"])
    NoMount(["/swagger 回 404"])
    CheckTTL{"release 且 JWT_TTL > 12h？"}
    WarnLog("寫 warn 日誌")
    Serve(["開始服務"])

    %% 連線區
    Boot ==> ReadEnv
    ReadEnv ==> IsSet
    IsSet == "否" ==> IsRelease
    IsSet -- "是" --> IsValid
    IsValid -- "否" --> FailFast
    IsValid -- "是" --> UseValue
    UseValue --> MountDecision
    IsRelease == "是" ==> DefaultOff
    IsRelease -- "否" --> DefaultOn
    DefaultOff ==> MountDecision
    DefaultOn --> MountDecision
    MountDecision -- "是" --> Mount
    MountDecision == "否" ==> NoMount
    NoMount ==> CheckTTL
    Mount --> CheckTTL
    CheckTTL -- "是" --> WarnLog
    WarnLog --> Serve
    CheckTTL == "否" ==> Serve
```

粗線是 Production 的預期路徑：未設定 `SWAGGER_ENABLED`、release、`JWT_TTL=2h`。`SWAGGER_ENABLED` 的解析在 `config.Load`（fail-fast），掛載與警告在 `router.newEngine`。

依據：`backend/internal/config/config.go`、`backend/internal/router/router.go`

## 前後端互動時序

```mermaid
sequenceDiagram
    participant Admin as 管理員
    participant FE as 後台前端
    participant BE as 後端
    Admin->>FE: 輸入帳密登入
    FE->>BE: POST /auth/login（不帶權杖）
    BE-->>FE: 200 token、expires_at（+2h）
    FE->>FE: 存 sessionStorage，清除逾期旗標
    Note over Admin,BE: 2 小時後權杖到期
    Admin->>FE: 儲存文章
    FE->>BE: PUT /articles/:id（帶權杖）
    BE-->>FE: 401 UNAUTHORIZED
    FE->>FE: 清除權杖，帶過權杖所以設逾期旗標
    FE-->>Admin: 登入畫面顯示「登入已逾期，請重新登入」
    Admin->>FE: 重新登入
    FE->>BE: POST /auth/login
    BE-->>FE: 200 新 token
    FE->>FE: 清除逾期旗標，回到後台
```

登入帳密錯誤時 `POST /auth/login` 也回 401，但請求沒帶權杖，不設逾期旗標，只顯示原本的登入失敗訊息。路徑前綴皆為 `/api/v1`。

依據：`frontend/lib/api.js`、`frontend/store/lake-context.jsx`、`frontend/components/admin/admin-shell.jsx`

## Decisions

### D1：以 `SWAGGER_ENABLED` 覆寫，未設定時跟 `GIN_MODE`

- **做法**：`ServerConfig` 新增 `SwaggerEnabled bool`。`config.Load` 讀 `SWAGGER_ENABLED`：空值時為 `GinMode != release`；`true`／`false` 照設定；其他值回錯誤（用 `strconv.ParseBool` 會接受 `1`、`t` 等寫法，改為只接受 `true`、`false` 兩個字串，錯誤訊息較明確）。`router.newEngine` 只在 `cfg.Server.SwaggerEnabled` 時掛 `/swagger/*any`。`_ "littleduck-backend/docs"` 的 import 保留（不影響行為，`make swag` 流程不變）。
- **不採用「只看 `GIN_MODE`」**：本機 compose 與 Staging 都是 release，會一起失去 Swagger，且沒有開回來的方法。
- **不採用「新增 `APP_ENV=production`」**：要在 Production `.env` 新增變數才生效，漏設就公開；`SWAGGER_ENABLED` 未設定時預設關閉，比較安全。
- 本機 compose 傳 `SWAGGER_ENABLED: "${SWAGGER_ENABLED:-}"`：預設跟 Production 一樣不掛載，開發者要看文件時 `SWAGGER_ENABLED=true docker compose up`。README 的 Swagger 網址說明一併改。

### D2：compose 以 `${ADMIN_PASSWORD:?…}` 讓啟動失敗

- 錯誤訊息：`ADMIN_PASSWORD 未設定：請在 backend/.env 或環境變數提供管理員密碼（見 backend/.env.example）`。compose 在建立任何容器前就失敗，包含 `docker compose config`。
- **不採用「交給後端 fail-fast」**：後端本來就要求 `ADMIN_PASSWORD` 非空，但要等映像建完、db 起來後 api 才會失敗，且容器會被 restart 反覆拉起；compose 層擋下比較早、訊息比較清楚。
- `ADMIN_USERNAME` 的預設 `admin` 保留（帳號不是秘密）。
- 根目錄 `CLAUDE.md`「## 執行驗證」的啟動與停止指令改為帶 `ADMIN_PASSWORD=ld-check-admin`（只用在本機一次性的檢查環境；`down` 也要帶，否則插值失敗）。

### D3：`JWT_TTL` 預設 2 小時，release 超過 12 小時只警告

- 範本與本機 compose 改 `2h`；Staging、Production 的實際值由合併後維運任務更新 `.env`。
- release 模式 `JWT_TTL > 12h` 時，在 `router.newEngine` 與 CORS 警告同處寫一筆 `log.Warn`（帶 `jwt_ttl` 欄位）。門檻以具名常數定義。
- **不採用「超過上限就啟動失敗」**：合併後 Staging 會自動以新映像部署，那時 Staging `.env` 還是 `24h`（維運任務在合併之後），硬性上限會讓 Staging 起不來。
- 數值 2 小時由 user 於 2026-12-06 確認。

### D4：前端以「請求時是否帶權杖」判斷逾期

- 新增 `frontend/lib/auth-expiry.mjs`，匯出純函式 `isSessionExpired(status, hadToken)`：`status === 401 && hadToken` 才回 `true`。單元測試放 `frontend/lib/auth-expiry.test.mjs`，`npm run test:design` 的 glob（`lib/*.test.mjs`）會自動涵蓋。
- `api.js` 的 `request` 在送出前記下 `token` 是否存在；401 時照舊 `clearToken()`，並以 `onUnauthorized({ expired: isSessionExpired(…) })` 通知。
- `lake-context.jsx` 新增 `sessionExpired` 狀態：handler 收到 `expired: true` 時設為 `true`；`login` 成功與 `logout` 時設回 `false`，透過 context 提供。
- `admin-shell.jsx` 的 `AdminLogin` 在 `sessionExpired` 時於表單上方顯示「登入已逾期，請重新登入」，樣式沿用登入錯誤訊息的元素。
- **不採用「依 `expires_at` 主動倒數登出」**：要多存一份到期時間並處理分頁休眠、時鐘差；伺服器 401 已是權威判斷，本次只補提示。
- 兩個檔案在 `design-sync/manifest.json` 有對應的設計檔，檔名不變，manifest 不必改；之後 `/design-pull` 移植時要保留這段提示（寫進 `handoff.md`）。

### D5：Drone 清理分 repo 與主機兩段

- repo 端在本 PR：依 runbook 第 8 節「觀察期後」刪檔、改 `render.sh` 用法與 `image-ref.sh`。`deploy/ci/test-verify-commit-status.sh` 的 `drone-only` fixture 保留：它驗證只有 Drone status 時檢查失敗，與 Drone 是否存在無關。`docs/cicd.md` 中「SDP-183 起由 Drone 換成 Woodpecker」與耗時對照屬於歷史紀錄，保留不改。
- runbook 第 8 節濃縮成「歷史紀錄」：保留切換日期（SDP-183 合併 2026-11-20、SDP-188 完成切換 2026-11-30）與本次 repo 清理，刪除切換操作步驟與回滾（repo 已沒有 Drone 設定，回滾不再可行）。**保留一份「待辦：主機與外部帳號清理（另開 issue）」清單**：停掉並刪除 `/opt/drone`、`/var/cache/drone-trivy`；移除主機上的 `littleduck-drone.conf` 並 reload，**之後**才 `certbot delete`（先刪憑證會讓下次 reload 時整個 mygo Nginx 起不來）；刪 `drone.` DNS；撤銷 OAuth App 與 GHCR PAT。`drone-deploy` 公鑰由本次維運任務移除，不列在待辦。第 1 節第 1 步「和 Drone 並行」、第 38 行「停 drone-runner」的判準、第 97 行表格那一列、第 2 節第 2 步最後一句一併移除或改寫。
- 主機端本次只做 `[OPS:post]` 移除 `drone-deploy` 公鑰，執行前向 user 確認觀察期已結束（2026-12-07 之後）。repo 刪掉 `drone.conf.template` 不影響主機上已安裝的 `littleduck-drone.conf`：CD 只渲染指定的站台（`backend-bundle.sh`／`frontend-bundle.sh`），不會去動 Drone 站台。
- `.woodpecker/*.yaml` 的 `appleboy/drone-scp`、`appleboy/drone-ssh` 是 Woodpecker 的 plugin 映像名稱，不是 Drone 殘留，不動。

### D6：JWT 秘鑰輪替程序寫在 runbook

在 `docs/deployment-runbook.md` 新增一節「JWT 秘鑰輪替」（放在第 7 節之後，既有被引用的章節編號不變；新節編號由後端 Agent 依實際結構決定，並更新目錄行）：

1. 產生新秘鑰：`openssl rand -base64 48`，Staging 與 Production 各自產生、不可共用。
2. 更新本機維運秘密檔（`~/.config/littleduck/secrets/littleduck/api-<環境>.env`）的 `JWT_SECRET`，經 `/ops api-<環境>` 推送 `.env` 並重啟 api 容器（user 核准）。
3. 驗證：健康檢查通過；以舊權杖呼叫任一受保護端點回 401；重新登入成功。
4. 說明：**輪替後所有現有登入立即失效**，管理員要重新登入；沒有雙秘鑰過渡期（單一管理員，不需要）。
5. 何時輪替：秘鑰可能外洩（`.env` 外流、主機入侵）、人員或裝置異動時；同節說明 `JWT_TTL` 的建議值與 release 超過 12 小時的警告。

## 執行驗證觀察點

指令在 worktree 根目錄執行；後端以 `CLAUDE.md`「## 執行驗證」的指令啟動（本次會改為帶 `ADMIN_PASSWORD=ld-check-admin`）。

1. `curl -s -o /dev/null -w '%{http_code}' localhost:18080/swagger/index.html` → `404`（本機 compose 為 release 且未設 `SWAGGER_ENABLED`，與 Production 相同）
2. `curl -s -o /dev/null -w '%{http_code}' localhost:18080/swagger/doc.json` → `404`
3. `curl -s -X POST localhost:18080/api/v1/auth/login -H 'Content-Type: application/json' -d '{"username":"admin","password":"ld-check-admin"}' | python3 -c 'import json,sys,base64;t=json.load(sys.stdin)["data"]["token"].split(".")[1];c=json.loads(base64.urlsafe_b64decode(t+"="*(-len(t)%4)));print(c["exp"]-c["iat"])'` → `7200`（權杖 `exp - iat` 為 2 小時）
4. `docker logs "ld-check-$(basename "$PWD")-api-1" 2>&1 | grep -c 'JWT_TTL'` → `0`（`JWT_TTL=2h` 不觸發效期警告）
5. `(cd backend && env -u ADMIN_PASSWORD docker compose -p ld-check-nopw config -q; echo "exit=$?") 2>&1` → 輸出含 `ADMIN_PASSWORD 未設定` 與 `exit=` 後接非 0 數字（worktree 內沒有 `backend/.env`）
6. `ls deploy/drone deploy/edge/drone.conf.template 2>&1 | grep -c 'No such file'` → `2`；`grep -rn 'DRONE_' deploy/ || echo none` → `none`

Production 的 `https://api.stevenshih-littleduck.com/swagger/index.html` 回 404 要等 user 在 Woodpecker 按 Deploy `production` 之後才看得到，不在 integrator 檢查範圍，寫在維運任務 5.2 的驗證。前端逾期提示需要登入狀態與權杖到期，`CLAUDE.md` 沒有帶登入的截圖方式，改以 `frontend/lib/auth-expiry.test.mjs` 的單元測試涵蓋。

## 變異測試目標

- `backend/internal/config/config.go`：`SWAGGER_ENABLED` 解析（空值依 `GIN_MODE`、`true`／`false`、無效值失敗）。決定 Production 是否公開文件，判斷反轉就會外洩（任務 1.1）。
- `backend/internal/router/router.go`：Swagger 條件掛載與 release 效期警告的門檻比較（任務 1.2）。
- `frontend/lib/auth-expiry.mjs`：`isSessionExpired` 的 401 與 `hadToken` 組合（任務 4.1）。

## Risks / Trade-offs

- [Staging 合併後到維運任務前的空窗] Staging 以新映像啟動、`.env` 仍是 `JWT_TTL=24h`、沒有 `SWAGGER_ENABLED` → 只會多一筆 warn 日誌、Staging Swagger 暫時 404；維運任務 5.1 更新後恢復。不影響服務。
- [Production 的 `.env` 先改、映像後換] 維運任務 5.2 以現行映像重啟，`JWT_TTL` 立即生效；Swagger 要等 user 按 Deploy 換新映像才關閉 → 任務 5.2 的驗證寫明兩段時間點。
- [CLAUDE.md 啟動指令與 compose 必須同一個 PR 一起改] 漏改會讓 integrator 執行驗證起不來 → 任務 2.3 同時改兩處，驗證時以新指令實際啟動。
- [編輯中權杖到期] debounce 中最後一筆未送出的變更會因 401 遺失；2 小時效期讓這件事比 24 小時更常發生 → 本次以逾期提示讓管理員知道原因；若實際使用不便，另開 issue 做到期前提醒或草稿暫存。
- [`drone-deploy` 公鑰誤刪] `authorized_keys` 同時有 Woodpecker 的 `ci_deploy` 公鑰，誤刪會讓 CD 失敗 → 任務 5.3 先 `grep -c drone-deploy` 確認恰好 1 行，刪除後以 `ssh -i ~/.ssh/ci_deploy` 驗證 CD 金鑰仍可登入。

## Migration Plan

1. PR 合併 → Woodpecker 自動部署 Staging（新映像）。
2. 維運 5.1：Staging `.env` 設 `JWT_TTL=2h`、`SWAGGER_ENABLED=true`，重啟並健康檢查。
3. 維運 5.2：Production `.env` 更新 `JWT_TTL`，以現行映像重啟並健康檢查；user 之後按 Deploy `production` 時 Swagger 才關閉。
4. 維運 5.3：向 user 確認觀察期已結束（2026-12-07 之後），再手動移除 `drone-deploy` 公鑰。

**回滾**：程式部分照 runbook 第 6 節換回前一個 `<version>-<sha>`；`.env` 的 `JWT_TTL` 改回原值重啟即可。移除公鑰可用 `sed -i.bak` 留下的 `authorized_keys.bak` 還原。

## 已確認的決定（user，2026-12-06）

- 觀察期等到合併時再確認；repo 端清理照做，公鑰移除任務執行前再問 user。
- `JWT_TTL=2h`；Staging 保留 Swagger（`SWAGGER_ENABLED=true`）；本機 `JWT_SECRET` 預設值不改。
- Drone 主機與外部帳號清理不納入本 issue，另開 issue。
