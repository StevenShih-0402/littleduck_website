# 程式碼審查：sdp-215-security-cleanup

## 第 1 輪 — PR 前 — 2026-12-07

- **範圍**：origin/main...HEAD（第 1 輪）
- **已審到**：f2920b0e25afe5afa7a8e55afe7bf7f1f756793e
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：`deploy/**`（刪除 `deploy/drone/`、`deploy/edge/drone.conf.template` 等）、`backend/docker-compose.yml`、`frontend/lib/auth-expiry.mjs`、`frontend/lib/auth-expiry.test.mjs`（PR 中第 7 步再以 `git diff --name-only` 確認）

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | FE | reviewer | 低 | 高 | `frontend/store/lake-context.jsx:113-118`、`frontend/components/admin/admin-shell.jsx:56,66` | tasks 4.2；frontend-data-layer › 後台登入保存與附帶權杖 › 帳密錯誤 | 權杖逾期出現提示後，管理員再輸錯密碼：登入的 401 帶 `expired:false`，handler 不重設 `sessionExpired`，畫面同時顯示「登入已逾期，請重新登入」與「帳密錯誤」。嚴格讀 spec（未帶權杖的 401 MUST NOT 顯示）不符，影響小。修法：`expired:false` 時設回 false，或登入失敗時清掉狀態。 | PR 備註 |
| 2 | FE | reviewer | 中 | 高 | `frontend/lib/auth-expiry.test.mjs`；`frontend/store/lake-context.jsx:107,115,140`、`frontend/lib/api.js:38,51` | frontend-data-layer › 權杖失效、重新登入後提示消失 | 只測純函式 `isSessionExpired`；`api.js` 傳遞 `hadToken`、context 設定／重設 `sessionExpired` 的邏輯沒有測試，寫反也能通過 `npm run test:design`。前端沒有元件／context 測試設施，design.md 已明列為取捨。 | PR 備註 |

- **結果**：通過

## 第 2 輪 — PR 中 — 2026-12-07

- **範圍**：origin/main...HEAD（PR 中第 1 輪）
- **已審到**：caa9dee6f158292c8d9a6ecf035a4d8ff3fd3ab0（收尾 HEAD）
- **審查指令**：
  - PR 中：CI 全綠（Woodpecker pipeline #54：`ci/woodpecker/pr/ci-backend`、`ci/woodpecker/pr/ci-frontend` pass。先前 Woodpecker 因主機磁碟滿 webhook 回 500，user 清理磁碟後以關閉／重開 PR 重新觸發）；`/code-review high /home/steven/side_projects/littleduck_website/wt/sdp-215-security-cleanup origin/main...HEAD`；/security-review 已跑（`cd <wt> && claude -p "/security-review"`，無發現）；reviewer 評定模式（已派）
- **高風險檔案**：`backend/docker-compose.yml`、`backend/internal/service/auth/auth_test.go`、`deploy/ci/image-ref.sh`、`deploy/drone/.env.example`（刪除）、`deploy/drone/docker-compose.yml`（刪除）、`deploy/edge/drone.conf.template`（刪除）、`deploy/edge/render.sh`、`frontend/lib/auth-expiry.mjs`、`frontend/lib/auth-expiry.test.mjs`、`openspec/changes/sdp-215-security-cleanup/specs/admin-auth/spec.md`
- **風險等級**：高 — 命中高風險檔案樣式（`deploy/**`、`backend/docker-compose*.yml`、路徑含 `auth`）；非破壞性 API 變更（`openapi.yaml` 為 `paths: {}`）；/security-review 無發現

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | FE | /code-review | — | — | `frontend/store/lake-context.jsx:114` | frontend-data-layer › 帳密錯誤 | 逾期提示在輸錯密碼後殘留。 | 不成立：重複第 1 輪 #1（已列 PR 備註） |
| 2 | BE | /code-review | 低 | 高 | `backend/.env.example:32` | backend-deployment › 管理員密碼不得有預設值 | 範本仍為 `ADMIN_PASSWORD=changeme`，照 README `cp .env.example .env` 後會帶著公開密碼通過 `${ADMIN_PASSWORD:?}` 檢查，主要影響本機。修法：值留空並註明必要。 | PR 備註 |
| 3 | BE | /code-review | 低 | 高 | `backend/README.md:104` | backend-deployment（compose 必填的連帶影響） | compose 每個子指令都會插值整份檔案，沒有 `backend/.env` 也沒設 `ADMIN_PASSWORD` 時，文件中的 `docker compose exec db psql ...` 會報「ADMIN_PASSWORD 未設定」。修法：指令前加 `ADMIN_PASSWORD=<密碼>` 或註明需 `backend/.env`。 | PR 備註 |
| 4 | BE | /code-review | — | — | `backend/internal/config/config.go:244-254` | backend-api-docs › 非 true／false／空值 MUST fail-fast；design D1 | `True`、`1`、尾端空白會啟動失敗。 | 不成立：spec 與 design D1 明訂的 fail-fast 行為，並有測試 |
| 5 | BE | /code-review | 低 | 高 | `docs/deployment-runbook.md:118`；`tasks.md` 5.1 | tasks 5.1；proposal「Staging 保留 Swagger」 | 合併後 Staging 自動部署，到 OPS:post 5.1 設好 `SWAGGER_ENABLED=true` 之前 Staging `/swagger/` 回 404（仍在 Basic Auth 後）。design.md 風險一節已列為接受的取捨，runbook 未寫。 | PR 備註 |
| 6 | BE | /code-review | 低 | 高 | `backend/internal/service/auth/auth_test.go:142`（新增）；`:70`、`:88`（既有） | tasks 2.2 | `tok, _ := oldSvc.Login(...)` 丟棄錯誤，Login 失敗時 nil panic，較難診斷；不會誤判通過。修法：`t.Fatalf` 檢查錯誤。 | PR 備註 |

- **結果**：通過
