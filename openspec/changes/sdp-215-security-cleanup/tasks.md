# Tasks：sdp-215-security-cleanup

後端任務（1–3）全部完成後，前端任務（4）才開工；維運任務（5）在合併後由主對話派維運 Agent。Go 檢查在 `backend/` 執行，前端檢查在 `frontend/` 執行（指令見 `CLAUDE.md`「## 檢查指令」）；後端每項都要 `gofmt -l .` 無輸出、`go vet ./...` 通過。

第 2.3、3.1、3.2 項改的是 `backend/` 以外的 `deploy/`、`docs/`、`CLAUDE.md`，已由 user 放寬進「後端子目錄」。第 2.4 項改根目錄 `README.md`，**不在放寬範圍內**：主對話要再放寬 `README.md`，或由主對話代改；後端 Agent 寫入被擋時，在 `handoff.md` 記錄並跳過 2.4 繼續後面的任務。shell 檢查：`docker run --rm -v "$PWD:/mnt" -w /mnt koalaman/shellcheck:v0.10.0 -s sh -S warning <檔案…>`（在 worktree 根目錄）。

## 1. 後端：Swagger 掛載開關

- [x] 1.1 [BE] `config.ServerConfig` 新增 `SwaggerEnabled bool`，`config.Load` 依 design D1 解析 `SWAGGER_ENABLED`（空值＝`GinMode != "release"`；只接受 `true`／`false`；其他值回錯誤，訊息含 `SWAGGER_ENABLED` 與允許值）（變異測試目標：`backend/internal/config/config.go`）。驗證：`go test ./internal/config/...` 涵蓋 debug 未設定→true、release 未設定→false、release＋`true`→true、debug＋`false`→false、`yes`→錯誤 五種情況 — config 解析 SWAGGER_ENABLED 並有 5 支測試
- [x] 1.2 [BE] `router.newEngine` 只在 `cfg.Server.SwaggerEnabled` 時掛 `/swagger/*any`；新增具名常數（12 小時），release 模式且 `cfg.Auth.JWTTTL` 超過它時 `log.Warn` 一筆（欄位 `jwt_ttl`），與 CORS 警告放在一起（變異測試目標：`backend/internal/router/router.go`）。既有 Swagger 相關測試（`TestNew_MountsSwaggerRoute`、`TestNew_SecurityHeadersOnAPIButNotStrictCSPOnSwagger`）的 cfg 改設 `SwaggerEnabled = true`。驗證：`go test ./internal/router/... ./internal/middleware/...` 涵蓋：`SwaggerEnabled=false` 時 `/swagger/index.html` 與 `/swagger/doc.json` 回 404 且 `/health` 照常；`true` 時 200；以 `zaptest/observer` 驗 release＋`24h` 有 1 筆含 `jwt_ttl` 的 warn、release＋`12h` 與 debug＋`24h` 都沒有 — Swagger 條件掛載與效期警告，含 4 支 router 測試

## 2. 後端：預設密碼與 JWT 效期

- [x] 2.1 [BE] `backend/docker-compose.yml`：`ADMIN_PASSWORD` 改為 `"${ADMIN_PASSWORD:?ADMIN_PASSWORD 未設定：請在 backend/.env 或環境變數提供管理員密碼（見 backend/.env.example）}"`；`JWT_TTL` 預設改 `2h`；新增 `SWAGGER_ENABLED: "${SWAGGER_ENABLED:-}"`；更新該段註解（不再寫「本機開發預設值」）。`backend/.env.example`：`JWT_TTL=2h`、註解說明建議值與 release 超過 12 小時的警告；新增 `SWAGGER_ENABLED=`（選填，說明未設定時 release 不公開，Production 不要設 `true`）。驗證：在 `backend/` 跑 `env -u ADMIN_PASSWORD docker compose config -q; echo $?` 輸出含 `ADMIN_PASSWORD 未設定` 且結束碼非 0；`ADMIN_PASSWORD=x docker compose config | grep -E 'JWT_TTL|ADMIN_PASSWORD'` 顯示 `JWT_TTL: 2h` 與 `ADMIN_PASSWORD: x` — compose 拿掉預設密碼、效期預設 2h、傳遞 SWAGGER_ENABLED
- [x] 2.2 [BE] `internal/service/auth/auth_test.go` 新增測試：以秘鑰 A 的 service 簽發的權杖，交給秘鑰 B 的 service `Parse` 回 401（對應 `specs/admin-auth`「以舊秘鑰簽發的權杖」）。驗證：`go test ./internal/service/auth/...` — 秘鑰輪替後舊權杖失效有測試
- [x] 2.3 [BE] 文件：`backend/README.md` 環境變數表新增 `SWAGGER_ENABLED`、`JWT_TTL` 說明改為建議 `2h`、本機啟動段落與「Swagger UI」網址註明要 `SWAGGER_ENABLED=true` 且要先提供 `ADMIN_PASSWORD`、路由表 `/swagger/*any` 標註「依 SWAGGER_ENABLED」；根目錄 `CLAUDE.md`「## 執行驗證」的後端**啟動與停止**兩行都改為以 `ADMIN_PASSWORD=ld-check-admin API_PORT=18080 docker compose …` 開頭（design D2）。驗證：在 worktree 根目錄以新的啟動指令實際 `up -d --build`，`curl -fsS localhost:18080/health` 成功，再以新的停止指令 `down -v` 成功 — backend/README、CLAUDE.md 執行驗證指令同步
- [x] 2.4 [BE] 根目錄 `README.md`「### 後端」：啟動指令前註明要先提供 `ADMIN_PASSWORD`（`backend/.env` 或環境變數），Swagger UI 那行註明需 `SWAGGER_ENABLED=true`，其餘指向 `backend/README.md`。必要性：compose 改完後原本的 `docker compose up --build` 沒帶密碼會失敗、Swagger 網址預設 404，不改就是錯的說明。驗證：`grep -n 'ADMIN_PASSWORD\|SWAGGER_ENABLED' README.md` 各至少 1 筆 — 根目錄 README 後端快速啟動同步

## 3. 後端（部署與文件）：Drone 清理與秘鑰輪替程序

- [x] 3.1 [BE] 刪除 `deploy/drone/`（`docker-compose.yml`、`.env.example`）與 `deploy/edge/drone.conf.template`；`deploy/edge/render.sh` 用法註解拿掉 `DRONE_HOST=…`；`deploy/ci/image-ref.sh` 的 sha 改為 `${CI_COMMIT_SHA:-$(git rev-parse HEAD)}`，註解拿掉 Drone fallback 說明（design D5）。驗證：`grep -rn -i 'drone' deploy/ | grep -v 'appleboy/drone-\|test-verify-commit-status'` 無輸出；`WOODPECKER_SITE_HOST=ci.example API_HOST=api.example API_STAGING_HOST=api-s.example FRONTEND_HOST=web.example FRONTEND_STAGING_HOST=web-s.example STAGING_GATE_TOKEN=$(printf '%064d' 0 | tr 0 a) sh deploy/edge/render.sh /tmp/ld-r` 成功且不產生 `littleduck-drone.conf`；`CI_COMMIT_SHA=abcdef1234 sh deploy/ci/image-ref.sh` 以 `-abcdef1` 結尾；`sh deploy/ci/test-verify-commit-status.sh` 全過；shellcheck 對 `render.sh`、`image-ref.sh` 無輸出 — 移除 repo 內的 Drone 部署檔與 fallback
- [x] 3.2 [BE] `docs/deployment-runbook.md`：第 8 節依 design D5 濃縮成歷史紀錄（保留日期與本次 repo 清理，刪除切換操作步驟與回滾；保留「待辦：主機與外部帳號清理（另開 issue）」清單，含站台先移除再刪憑證的順序），開頭目錄行同步；第 1 節（Drone 並行、停 drone-runner 判準、排錯表的切換前那一列）與第 2 節第 2 步最後一句移除或改寫；新增「JWT 秘鑰輪替」一節（design D6 的 5 點）；第 2 節 `.env` 欄位說明補 `JWT_TTL=2h`、Production 不設 `SWAGGER_ENABLED`；第 7 節提到 Staging `/swagger/` 的段落註明需 `SWAGGER_ENABLED=true`（Staging 保留 Swagger）。驗證：`grep -n -i 'drone' docs/deployment-runbook.md` 只剩第 8 節歷史紀錄與待辦清單、`appleboy/drone-*` plugin 名稱；文件內的章節錨點連結（`grep -o '](#[^)]*)' docs/deployment-runbook.md`、`docs/cicd.md` 指向 runbook 的連結）都對得到現有標題 — runbook 移除 Drone 操作、新增秘鑰輪替程序
- [x] 3.3 [BE] 定稿 `openapi.yaml`（維持 `paths: {}`，若實作與 description 不符就更新），在 `handoff.md` 記錄：新環境變數 `SWAGGER_ENABLED`、`JWT_TTL` 建議值、`CLAUDE.md` 啟動指令已改、無 schema 變更、前端要保留的 design-sync 注意事項。驗證：在 `backend/` 跑 `gofmt -l .`（無輸出）、`go vet ./...`、`go test ./...` 全過；以 `CLAUDE.md` 新的啟動指令起服務，跑 design「執行驗證觀察點」1–6，結束後停止 — 後端全部檢查與觀察點 1–6 通過

## 4. 前端：權杖到期提示

- [x] 4.1 [FE] 新增 `frontend/lib/auth-expiry.mjs`，匯出 `isSessionExpired(status, hadToken)`（design D4），檔頭註解寫用途；新增 `frontend/lib/auth-expiry.test.mjs`（變異測試目標：`frontend/lib/auth-expiry.mjs`）。驗證：在 `frontend/` 跑 `npm run test:design`，涵蓋 401＋有權杖→true、401＋無權杖→false、403＋有權杖→false、200＋有權杖→false — 逾期判斷純函式與 4 支測試
- [x] 4.2 [FE] `frontend/lib/api.js` 在送出前記下是否帶權杖，401 時以 `onUnauthorized({ expired })` 通知；`frontend/store/lake-context.jsx` 新增 `sessionExpired` 狀態（handler 收到 `expired: true` 設 `true`，`login` 成功與 `logout` 設回 `false`）並放進 context；`frontend/components/admin/admin-shell.jsx` 的 `AdminLogin` 在 `sessionExpired` 時於表單上方顯示「登入已逾期，請重新登入」，樣式沿用登入錯誤訊息。`design-sync/manifest.json` 檔名對應不變。驗證：在 `frontend/` 跑 `npm run lint`、`npm run typecheck`、`npm run test:design`、`npm run build` 全過；`grep -n '登入已逾期，請重新登入' components/admin/admin-shell.jsx` 有 1 筆 — 後台權杖到期導回登入並顯示提示

## 5. 維運

Drone 的主機與外部帳號清理（`/opt/drone`、主機上的 Drone 站台與憑證、`drone.` DNS、OAuth App、GHCR PAT）不在本 issue，另開 issue。

- [ ] 5.1 [OPS:post][host-ops] api-staging：Staging CD 部署完成後，`.env` 設 `JWT_TTL=2h` 與 `SWAGGER_ENABLED=true`，重啟 api 並跑健康檢查（ops/host-ops.toml 的 health）；確認 api 日誌沒有 `jwt_ttl` 警告
- [ ] 5.2 [OPS:post][host-ops] api-production：`.env` 設 `JWT_TTL=2h`（不設 `SWAGGER_ENABLED`），以現行映像重啟 api 並跑健康檢查（ops/host-ops.toml 的 health）。user 之後在 Woodpecker 按 Deploy `production` 換上新映像時，確認 `curl -s -o /dev/null -w '%{http_code}' https://api.stevenshih-littleduck.com/swagger/index.html` 回 `404`
- [ ] 5.3 [OPS:post][host-ops] api-production（同一台 Hetzner 主機）：**執行前向 user 確認 runbook 第 8 節觀察期已結束（2026-12-07 之後）**；確認後從 `deploy` 帳號移除 `drone-deploy` 公鑰（`~/.ssh` 在 ldops 的 deny_paths，只能手動），先確認恰好 1 行，刪除後確認 Woodpecker 的 `ci_deploy` 仍可登入 — 手動：`ssh littleduck-hetzner 'test "$(grep -c drone-deploy /home/deploy/.ssh/authorized_keys)" = 1 && sed -i.bak "/drone-deploy/d" /home/deploy/.ssh/authorized_keys' && ssh -i ~/.ssh/ci_deploy -o IdentitiesOnly=yes deploy@"$(ssh -G littleduck-hetzner | awk '/^hostname /{print $2}')" 'echo ok'`