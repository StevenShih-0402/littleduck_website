<!-- handoff.md 範本：複製到 openspec/changes/<change-id>/handoff.md。「狀態」區塊就地改值、永遠反映最新進度；下方各角色紀錄只追加，不改前面的內容。 -->
# Handoff：sdp-215-security-cleanup

## 狀態

<!-- 就地改值，不追加。中斷後重新派工時，開發 Agent 以這裡判斷從哪裡接續；不寫 commit SHA（以 git log --grep "wip(<ISSUE-ID>): <任務編號>" 對應）。
  階段由誰寫入：proposal（architect 建立；主對話提交提案時更新「最後完成」）→ backend（後端 Agent 開工）
  → frontend（後端 Agent 交棒，或沒有 [BE] 任務時前端 Agent 開工）→ integrating（最後一個開發 Agent 交接）→ reviewing（integrator 檢查通過；主對話做 PR 前審查）
  → ops-pre（選用：有 [OPS:pre] 任務時，主對話在 PR 前審查通過後執行維運；完成後改回 reviewing）
  → pr-checking（integrator 收尾重切並開 PR 後；主對話做 PR 中檢查）
  → awaiting-approval（只有高風險：主對話等待 user 回覆「合併」）→ archived（integrator 歸檔；之後由 integrator 合併）
  → ops-post（選用：合併後有 [OPS:post] 任務時，主對話執行維運與健康檢查；分支已合併，只寫在 worktree、不 commit）。
  integrator 檢查、PR 前審查、CI 或 PR 中檢查退回時改回被退回那一端的 backend／frontend（退回 architect 為 proposal）。
  合併隊列失敗不改階段，停下交給 user。 -->

- **階段**：awaiting-approval <!-- proposal | backend | frontend | integrating | reviewing | ops-pre | pr-checking | awaiting-approval | archived | ops-post -->
- **最後完成**：PR 中檢查
- **下一步**：等待 user 回覆「合併」後歸檔
- **暫停原因**：高風險，等待 user 回覆合併
- **更新**：主對話 — 2026-12-07

## 維運紀錄

<!-- 只有 tasks.md 有 [OPS] 任務時才會用到，由主對話（/ship-issue 第 5.5、10.5 步）就地追加列；沒有維運任務就留空表。
  結果：已執行／手動完成／待手動／失敗。plan id 沒有（手動或未執行）時寫「—」。稽核紀錄以 ldops audit --run <plan id> 查。 -->

| 任務 | 角色 | 目標 | plan id | 結果 | 時間 |
|------|------|------|---------|------|------|

---

## architect（hikaru）— 2026-12-06

- **做了什麼**：建立 proposal、design（資料流圖、前後端時序圖、執行驗證觀察點 6 點、變異測試目標 3 項）、5 份 delta spec（backend-api-docs、admin-auth、backend-deployment、frontend-data-layer、staging-access）、`openapi.yaml`（`paths: {}`，無 API 變動）、tasks（[BE] 8、[FE] 2、[OPS:post] 6）。
- **未完成**：待確認問題見下；答案與 design 預設不同時退回 architect 修訂。
- **風險**：
  - 高風險：命中 `deploy/**`、`backend/docker-compose*.yml`、檔名含 `auth` 的前端檔。
  - 任務 2.3、3.1、3.2 改 `deploy/`、`docs/`、根目錄 `README.md`、`CLAUDE.md`，後端 Agent 寫入範圍需由主對話暫時放寬。
  - `CLAUDE.md`「## 執行驗證」啟動與停止指令改為帶 `ADMIN_PASSWORD=ld-check-admin`（任務 2.3）；漏改則 integrator 執行驗證起不來。
  - Drone 主機清理（5.3、5.4）不在 ldops 範圍，只能手動；先移站台再刪憑證。
- **API 契約變動**：無
- **退回**：無
- **待確認問題**：
  1. runbook 第 8 節觀察期：Drone 實際停用在 SDP-188（2026-11-30），7 天到 2026-12-07；是否視為已結束、可做 5.3–5.6 的不可回滾清理？
  2. `JWT_TTL` 縮短為多少（預設提案 2h）？
  3. Staging 是否保留 Swagger（預設提案：Staging `.env` 設 `SWAGGER_ENABLED=true`，仍在 Basic Auth 後面）？
  4. Drone 主機與外部帳號清理（停 `/opt/drone`、站台、憑證、DNS、OAuth App、GHCR PAT）是否一併納入本 issue（預設納入，5.3–5.6）？
  5. 本機 compose 的 `JWT_SECRET` 預設值 `dev-secret-change-me` 是否也要拿掉（預設不改）？

## architect（hikaru）— 2026-12-06 修訂（依 user 答覆）

- **做了什麼**：
  - 待確認問題 1–5 已由 user 答覆：觀察期等合併時再確認（公鑰任務執行前再問）；`JWT_TTL=2h`；Staging 保留 Swagger；Drone 主機與外部帳號清理不納入、另開 issue；`JWT_SECRET` 本機預設不改。
  - 刪除原 5.3（停 Drone、站台、憑證）、5.5（`drone.` DNS）、5.6（OAuth App、GHCR PAT），原 5.4 改編號為 5.3，並加上「執行前向 user 確認觀察期已結束（2026-12-07 之後）」。
  - proposal 新增「範圍外／後續事項」；design D5 改為 runbook 第 8 節保留主機與外部帳號清理的待辦清單；任務 3.2 同步。
  - 寫入範圍已放寬（`backend/`、`.woodpecker/`、`.github/`、`deploy/`、`docs/`、`CLAUDE.md`），但不含根目錄 `README.md`。原 2.3 中的根目錄 README 改動拆成 2.4，保留的理由：compose 改完後 README 的 `docker compose up --build` 沒帶密碼會失敗、Swagger 網址預設 404。需主對話再放寬 `README.md` 或代改。
- **任務數**：[BE] 9、[FE] 2、[OPS:pre] 0、[OPS:post] 3。
- **API 契約變動**：無
- **退回**：無（user 答覆修訂，不計退回）
- **待確認問題**：無

## backend（yasumi）— 2026-12-06

- **做了什麼**：
  - 1.1 `config.ServerConfig.SwaggerEnabled`，解析 `SWAGGER_ENABLED`（空值依 `GIN_MODE`，只接受 `true`／`false`）；1.2 `router.newEngine` 條件掛載 `/swagger/*any`，release 且 `JWT_TTL > 12h` 寫 `jwt_ttl` warn。
  - 2.1 compose：`ADMIN_PASSWORD` 必填、`JWT_TTL` 預設 `2h`、傳遞 `SWAGGER_ENABLED`；`.env.example` 同步。2.2 秘鑰輪替後舊權杖 401 測試。2.3 `backend/README.md` 與 `CLAUDE.md` 執行驗證指令（帶 `ADMIN_PASSWORD=ld-check-admin`）。
  - 3.1 刪 `deploy/drone/`、`deploy/edge/drone.conf.template`，改 `render.sh` 用法與 `image-ref.sh`。3.2 runbook：第 8 節濃縮為歷史紀錄＋待辦清單、新增第 7a 節「JWT 秘鑰輪替」、第 1／2／7 節更新。
- **未完成**：**2.4 根目錄 `README.md` 被跳過**——寫入被權限擋下（不在放寬範圍），依 tasks.md 說明未重試。需主對話代改或放寬後補做：「### 後端」啟動指令前加 `ADMIN_PASSWORD=<密碼>`（或寫在 `backend/.env`），Swagger UI 那行註明需 `SWAGGER_ENABLED=true`。
- **驗證**：`gofmt -l .` 無輸出、`go vet ./...`、`go test ./...` 全過；以新啟動指令跑觀察點 1–6 全過（404／404／7200／0／exit=1 含 `ADMIN_PASSWORD 未設定`／2 與 none）；`test-verify-commit-status.sh` ALL PASS（本機無 jq，以 docker 的 jq 包成 shim 執行）；`image-ref.sh` 以 `-abcdef1` 結尾；`render.sh` 不產生 drone 站台。shellcheck 對 `render.sh` 回報第 15 行 SC2046，是既有程式碼、非本次修改。
- **migration**：無 schema 變更（無新 model 欄位），無不相容變更。
- **新環境變數／建議值**：`SWAGGER_ENABLED`（選填，`true`／`false`）；`JWT_TTL` 建議 `2h`。
- **API 契約變動**：無。`openapi.yaml` 維持 `paths: {}`，description 與實作一致，未改。
- **給前端**：`CLAUDE.md` 啟動指令已改；`api.js`／`lake-context.jsx`／`admin-shell.jsx` 在 `design-sync/manifest.json` 有對應設計檔，之後 `/design-pull` 移植要保留「登入已逾期」提示。
- **風險**：命中高風險樣式（`deploy/**`、`backend/docker-compose*.yml`、`.claude` 外的流程文件）。
- **退回**：無

## frontend（fujimori）— 2026-12-06

- **做了什麼**：4.1 新增 `lib/auth-expiry.mjs`（`isSessionExpired`）與 4 支測試；4.2 `api.js` 送出前記下是否帶權杖，401 時以 `onUnauthorized({ expired })` 通知；`lake-context.jsx` 新增 `sessionExpired`（逾期設 true，login 成功與 logout 設回 false）；`AdminLogin` 在逾期時顯示「登入已逾期，請重新登入」。`design-sync/manifest.json` 對應不變。
- **未完成**：無（2.4 根目錄 README 仍待主對話代改，屬後端任務）。
- **檢查**：`npm run lint`（0 error，9 個既有 `<img>` warning）、`npm run typecheck`、`npm run test:design`（53 pass）、`npm run build` 皆通過。
- **仍靠 mock**：無。
- **風險**：命中高風險樣式（檔名含 `auth`）；後續 `/design-pull` 要保留逾期提示。
- **API 契約變動**：無。**退回**：無。

## backend（yasumi）接續 — 2.4

- **做了什麼**：2.4 根目錄 `README.md`「### 後端」：註明啟動前要提供 `ADMIN_PASSWORD`、啟動指令帶入密碼、Swagger 需 `SWAGGER_ENABLED=true` 否則 404，細節仍指向 `backend/README.md`。`tasks.md` 2.4 已勾選。
- **驗證**：`grep -n 'ADMIN_PASSWORD\|SWAGGER_ENABLED' README.md` 各有命中。
- **狀態**：階段維持 integrating，下一步等待 integrator 檢查。**API 契約變動**：無。**退回**：無。

## integrator（teshima）— 檢查通過

- 後端（`backend/`）：`gofmt -l .` 無輸出；`go vet ./...` 通過；`go test -count=1 ./...` 全部 ok。
- 前端（`frontend/`）：`npm ci`；`npm run test:design` 53 pass；`npm run lint` 0 error（9 個既有 `<img>` warning）；`npm run typecheck` 通過；`npm run build` 通過；`npm audit --audit-level=high` 僅 7 個 moderate，無 high。
- 規格：`openspec validate sdp-215-security-cleanup --strict` valid；`openspec validate --specs` 30 passed。
- 變異測試：略過（CLAUDE.md 未設定變異測試）。
- migration：無 schema 變更，不適用。
- 執行驗證（專案通用，以 worktree CLAUDE.md 帶 ADMIN_PASSWORD 的指令啟停）：health `{"status":"ok","database":"up"}`；`/api/v1/articles` 200；`/blog/a1` 200。
- 執行驗證（本次專屬 1–6）：swagger/index.html 404；swagger/doc.json 404；JWT exp-iat=7200；日誌 `JWT_TTL` 命中 0；無 ADMIN_PASSWORD 時 compose 報「ADMIN_PASSWORD 未設定」且 exit=1；deploy/drone 與 drone.conf.template 均不存在（2）、`DRONE_` 無（none）。無截圖觀察點。服務已停止，無殘留容器與 3100 埠程序。
- 核對：tasks 只剩 5.1–5.3 三項 `[OPS:post]` 未勾；worktree 乾淨且與 origin 同步；後端 commit 未動前端、前端 commit 未動後端；開發 Agent 未改 proposal.md；無 spec-sync.yaml（不適用）；API 無變動。
- 規格免同步聲明：無。
- 風險：命中高風險樣式（`deploy/**`、`backend/docker-compose*.yml`、檔名含 auth）；本機無 jq（後端 Agent 以 docker jq 驗證 verify-commit-status 測試，本次未重跑）；前端逾期提示僅單元測試涵蓋。
- 退回：無

## integrator（Teshima）— 收尾

- 重切前 SHA（OLD）：`a67ad85478c1c139cc0a6f5aa3d52c6608ae211b`
- 重切起點（FROM）：`6afa1de7145b62cc8073ca64a2bc70ad94b12fe2`
- 重切後 commit：
  - `7cec407` feat(api): Swagger 改由 SWAGGER_ENABLED 條件掛載並補 JWT 效期警告與輪替測試（含變更目錄）
  - `e1bbb38` chore(deploy): compose 移除預設密碼、移除 Drone 部署檔並更新 runbook 與文件
  - `caa9dee` feat(web): 後台權杖逾期導回登入並顯示提示
- tree 比對：`git diff OLD HEAD` 為空
- PR：https://github.com/StevenShih-0402/littleduck_website/pull/37
- 附進 PR 的 review.md 備註：2 條（皆 FE）
- 風險：無新增

**收尾 HEAD**：`caa9dee6f158292c8d9a6ecf035a4d8ff3fd3ab0`
