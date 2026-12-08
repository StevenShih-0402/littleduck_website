# Proposal：sdp-213-ci-supply-chain

## Why

SDP-190 第 7 項拆出：CI／CD 與 compose 的映像只用 tag，tag 可以被覆寫（2026-03 Trivy 的 Docker Hub tag 被換成惡意映像就是實例）；Trivy 停在 0.58.1，沒有 `--ignore-unfixed`，也沒有排程掃描，部署後才揭露的弱點要等下一次 push 才會發現；後端沒有 govulncheck；沒有 Dependabot；前端 `npm ci` 會執行任何套件的 install script。這些都是供應鏈的缺口，現在補上，之後的依賴更新才有自動化與把關。

## What Changes

- **映像改用 digest**：`.woodpecker/` 全部步驟與 service、`backend/Dockerfile`、`frontend/Dockerfile`、`backend/docker-compose*.yml` 的 `postgres`、`deploy/woodpecker/docker-compose.yml` 都改成 `name:tag@sha256:<digest>`（保留 tag 給人看與給 Dependabot 判斷版本線）。新增 `deploy/ci/check-image-digests.sh`，後端 CI 第一步檢查上述檔案沒有未釘 digest 的映像。
  - 不在範圍：`deploy/drone/`（SDP-215 會刪除）、本 repo 自己建的 `littleduck-api`／`littleduck-web`（以變數帶入不可變的 `<version>-<sha>` tag，見 design 決策 2）、本機測試腳本與文件範例中的 `docker run`。
- **Dependabot**：新增 `.github/dependabot.yml`，涵蓋 gomod（`/backend`）、npm（`/frontend`）、docker（`/backend`、`/frontend` 的 Dockerfile）、docker-compose（`/backend`、`/deploy/woodpecker`），每週一次、minor／patch 分組。
- **Trivy**：升級到目前最新的正式版本並以 digest 釘選（避開 2026-03 遭竄改的 0.69.4–0.69.6）；CI 與 CD Staging 的掃描加上 `--ignore-unfixed`；新增 `.woodpecker/scan-backend.yaml`、`scan-frontend.yaml`，只由名為 `weekly-scan` 的 Woodpecker cron 觸發，以 `main` 建置映像後掃描。
- **govulncheck**：`ci-backend` 新增 `govulncheck` 步驟（固定版本），有可達的已知弱點即失敗。
- **前端 install script**：新增 `frontend/.npmrc` 設 `ignore-scripts=true`，`frontend/Dockerfile` 的 deps 階段一併複製 `.npmrc`。目前 lockfile 中帶 install script 的只有 `fsevents`（macOS 專用、選用、dev），不需要白名單；白名單機制與理由寫進 `.npmrc` 註解與 `docs/cicd.md`。
- **文件**：`docs/cicd.md` 更新 CI 階段表、排程掃描、digest 更新程序、Dependabot 說明；`CLAUDE.md`「檢查指令」後端「相依套件弱點」補上 govulncheck。
- **維運**：合併後在 Woodpecker 建立 `weekly-scan` cron，並在 GitHub 打開 Dependabot alerts 與 security updates（承接 SDP-190 的手動項目，見 design 決策 7）。
- 非破壞性：沒有 API、資料表或執行期行為變更。

## Capabilities

### New Capabilities

- `supply-chain-security`：映像 digest 釘選、依賴自動更新（Dependabot）、前端禁止 install script、排程弱點掃描。

### Modified Capabilities

- `ci-pipeline`：後端 CI 門檻加入映像 digest 檢查與 govulncheck；前後端的映像掃描只擋已有修正版本的 CRITICAL／HIGH。
- `backend-delivery`：CD Staging 的映像掃描只擋已有修正版本的弱點。
- `frontend-delivery`：同上。

## Impact

- **預計修改的檔案**（供判斷能否與其他 issue 並行）：
  - 後端子目錄：`backend/Dockerfile`、`backend/docker-compose.yml`、`backend/docker-compose.prod.yml`、`backend/docker-compose.staging.yml`；若 govulncheck 有發現，另含 `backend/go.mod`、`backend/go.sum`。
  - 前端子目錄：`frontend/.npmrc`（新）、`frontend/Dockerfile`（`package.json`、`package-lock.json` 不變）。
  - repo 根目錄：`.woodpecker/*.yaml`（6 個改、2 個新）、`.github/dependabot.yml`（新）、`deploy/woodpecker/docker-compose.yml`、`deploy/ci/check-image-digests.sh`（新）、`deploy/ci/test-check-image-digests.sh`（新）、`docs/cicd.md`、`CLAUDE.md`。
  - 與 SDP-215（清理 Drone，會動 `deploy/drone/`、`docs/`、`.woodpecker/`）、SDP-211（後端容器加固，會動 `backend/Dockerfile`、compose）、SDP-212（備份排程，可能新增 cron workflow）有檔案重疊，**不建議並行**。
- **高風險**：命中 `.woodpecker/**`、`deploy/**`、`**/Dockerfile`、`backend/docker-compose*.yml`。
- **寫入範圍**：大部分檔案在 `backend/`、`frontend/` 之外，後端 Agent 需要暫時放寬寫入範圍（見 design 決策 9 與待確認問題）。
- API：無（`openapi.yaml` 為 `paths: {}`）。資料表：無。
- 外部：Woodpecker 新增 cron；GitHub 開始收到 Dependabot PR（不經 `/ship-issue`，由 user 自行審核合併）。
