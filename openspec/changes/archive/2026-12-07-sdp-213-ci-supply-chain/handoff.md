<!-- handoff.md 範本：複製到 openspec/changes/<change-id>/handoff.md。「狀態」區塊就地改值、永遠反映最新進度；下方各角色紀錄只追加，不改前面的內容。 -->
# Handoff：sdp-213-ci-supply-chain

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

- **階段**：archived <!-- proposal | backend | frontend | integrating | reviewing | ops-pre | pr-checking | awaiting-approval | archived | ops-post -->
- **最後完成**：integrator 歸檔
- **下一步**：合併（合併後執行 [OPS:post] 4.1、4.2）
- **暫停原因**：無
- **更新**：integrator — 2026-12-07

## 維運紀錄

<!-- 只有 tasks.md 有 [OPS] 任務時才會用到，由主對話（/ship-issue 第 5.5、10.5 步）就地追加列；沒有維運任務就留空表。
  結果：已執行／手動完成／待手動／失敗。plan id 沒有（手動或未執行）時寫「—」。稽核紀錄以 ldops audit --run <plan id> 查。 -->

| 任務 | 角色 | 目標 | plan id | 結果 | 時間 |
|------|------|------|---------|------|------|

---

## architect（Hikaru）— 2026-12-06 22:05

- **做了什麼**：依 SDP-213 建立提案（proposal、design、4 份 delta spec、tasks、openapi.yaml）。任務：`[BE]` 8 項（1.1、2.1–2.7）、`[FE]` 2 項（3.1–3.2）、`[OPS:post][service-ops]` 2 項（4.1 woodpecker cron、4.2 GitHub Dependabot alerts／security updates）、`[OPS:pre]` 0 項。
- **未完成**：無。
- **風險**：
  - 命中高風險檔案樣式（`.woodpecker/**`、`deploy/**`、`**/Dockerfile`、`backend/docker-compose*.yml`），PR 中要等 user 回覆「合併」。
  - `[BE]` 任務大多在 repo 根目錄（`.woodpecker/`、`.github/`、`deploy/`、`docs/`、`CLAUDE.md`），超出後端 Agent 的寫入範圍；派工前要先放寬（design 決策 9）。
  - Trivy 新版本與 govulncheck 可能讓現有映像／程式碼出現新發現，處理方式見 design 決策 5、6。
  - 與 SDP-215、SDP-211、SDP-212 有檔案重疊，不建議並行。
  - 無 schema 變更；無新環境變數或 CI secret。
- **API 契約變動**：無（`openapi.yaml` 為 `paths: {}`）。
- **退回**：無。
- **待確認問題**：
  1. 後端 Agent 的寫入範圍如何放寬到 `.woodpecker/`、`.github/`、`deploy/`、`docs/`、`CLAUDE.md`？建議在主 checkout 的 `CLAUDE.md`「## agent-team 設定」把「後端子目錄」暫時改為 `backend/、.woodpecker/、.github/、deploy/、docs/、CLAUDE.md`（不 commit，本 issue 合併後改回）。

---

## backend（Yasumi）— 2026-12-06

### 1.1 版本與 digest 盤點（2026-12-06，multi-arch index digest）

| name:tag | digest | 來源 |
|---|---|---|
| postgres:16 | sha256:ce81150802644ddfac1db4da9e63be6f2a3818aa6ee98a7a28838aeea65dc37a | Docker Hub |
| golang:1.26-alpine | sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab | Docker Hub |
| alpine:3.21 | sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab | Docker Hub |
| **node:24-alpine（任務 3.2 沿用）** | sha256:c20202e30389495313c0525dea9595a486ff2b09dda6bdf40bf95706e2498a54 | Docker Hub |
| securego/gosec:2.21.4 | sha256:b7ea2a183d57acaf069936794e20d3f93ae54639276c72d7228d01c82be6167c | Docker Hub |
| docker:27.5.1-cli | sha256:851f91d241214e7c6db86513b270d58776379aacc5eb9c4a87e5b47115e3065c | Docker Hub |
| aquasec/trivy:0.77.0（新，取代 0.58.1） | sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36 | Docker Hub 與 ghcr.io/aquasecurity/trivy:0.77.0 digest 相同；GitHub release v0.77.0 為最新正式版（非 0.69.4–0.69.6） |
| appleboy/drone-scp:1.6.14 | sha256:0e0597678b948b0aa09888c66ac75af904cce81baf6af955208527d259c61818 | Docker Hub |
| appleboy/drone-ssh:1.8.0 | sha256:cd14570676f022faf800e7a92ef26025fcb834e0943c199b6a6aa8d8802e383f | Docker Hub |
| curlimages/curl:8.11.1 | sha256:c1fe1679c34d9784c1b0d1e5f62ac0a79fca01fb6377cdd33e90473c6f9f9a69 | Docker Hub |
| woodpeckerci/woodpecker-server:v3.20.1 | sha256:0f31560e29d67ec4a06d6eeee4bac38d2a2697a6a741b8a0db3998180f3a3517 | Docker Hub |
| woodpeckerci/woodpecker-agent:v3.20.1 | sha256:a7d7299a13add0b3936fa0ac9ed23507fe283a7fc7d9596c4289d7e8206541eb | Docker Hub |

govulncheck：`golang.org/x/vuln` v1.10.0（Go proxy @latest，2026-11-17）。

### 2.4 govulncheck 結果

- 以本機 Go 1.26.0 直接跑會報 41 個標準庫弱點（本機工具鏈過舊，非 CI 實況）；以 CI 用的 `golang:1.26-alpine@sha256:ecb67f98…`（go1.26.11）執行才是準的，標準庫 0 個。
- 模組層級有 2 個實際可達的弱點，已升級（間接依賴）：`github.com/jackc/pgx/v5` v5.9.0 → v5.9.2、`github.com/quic-go/quic-go` v0.59.0 → v0.59.1（`backend/go.mod`、`go.sum`）。
- 注意：`CLAUDE.md` 檢查指令用本機工具鏈執行，工具鏈比映像舊時會報標準庫誤報；以 CI（映像內 go）為準。

### 2.6 cron 事件 exec 用法

`woodpecker-cli exec` 沒有指定 cron 名稱的旗標，改以 `--metadata-file` 帶入（檔案放在掛載目錄內，跑完刪除）：

```bash
echo '{"curr":{"event":"cron","cron":"weekly-scan","commit":{"branch":"main"}}}' > meta-cron.json
docker run --rm --group-add "$(stat -c %g /var/run/docker.sock)" -v /var/run/docker.sock:/var/run/docker.sock -v "$PWD:$PWD" -w "$PWD" woodpeckerci/woodpecker-cli:v3.20.1 exec --repo-trusted-volumes --metadata-file meta-cron.json .woodpecker/scan-backend.yaml
```

缺少 `commit.branch` 時 `branch: main` 條件不符，會回 `no workflows to execute (all filtered out)`。已寫入 docs/cicd.md。

### 給前端與後續的注意

- 本機若有舊的 `node:24-alpine` 快取，`frontend/Dockerfile` 以 tag 建置會用到舊映像（alpine 3.24.4 的 openssl 3.5.9），Trivy 會報 `CVE-2026-107494`（HIGH，有修正版）；以 1.1 的 digest 拉取的新映像不受影響（已用 `docker pull node:24-alpine@sha256:c20202e3…` 並 tag 為 `node:24-alpine` 後，scan-frontend exec 成功）。前端任務 3.2 改成 digest 後即不依賴本機快取。
- 本機 `docker pull` 曾遇 Docker Hub 匿名限額 429（每小時 100 次），已自行恢復。

### 交接摘要

- **做了什麼**：[BE] 1.1、2.1–2.7 全部完成並勾選。新增 `deploy/ci/check-image-digests.sh` 與測試、`.github/dependabot.yml`、`.woodpecker/scan-{backend,frontend}.yaml`；`.woodpecker/`、Dockerfile（後端）、compose、`deploy/woodpecker/docker-compose.yml` 全部釘 digest；Trivy 0.58.1 → 0.77.0 並加 `--ignore-unfixed`；`ci-backend` 加 `image-digests`、`govulncheck`；`go.mod`／`go.sum` 升級 pgx v5.9.2、quic-go v0.59.1；`docs/cicd.md`、`CLAUDE.md` 同步。
- **未完成**：無。`frontend/Dockerfile` 仍是未釘選，`sh deploy/ci/check-image-digests.sh`（不帶參數）會在 [FE] 3.2 完成前報 3 筆；完整 `ci-backend`（含 `image-digests`）與 `ci-frontend` exec 留給 3.2。
- **風險**：命中高風險檔案樣式（見 architect 節）；schema 無變更（AutoMigrate 不受影響，不是不相容變更）；實際依賴升級僅 2 個間接依賴的 patch 版。
- **API 契約變動**：無（`openapi.yaml` 維持 `paths: {}`，與實作一致，未修改）。
- **待 [OPS:post]**：建立 cron `weekly-scan`、Dependabot alerts／security updates。
- 為驗證而產生的 `.gomodcache` 已 chown 回使用者。

---

## frontend（Fujimori）— 2026-12-06

- **做了什麼**：3.1 新增 `frontend/.npmrc`（`ignore-scripts=true`，含白名單做法註解）；3.2 `frontend/Dockerfile` 三個 `FROM` 釘 `node:24-alpine@sha256:c20202e3…`，deps 階段 `COPY` 帶入 `.npmrc`。
- **驗證**：`npm config get ignore-scripts` 為 true；`rm -rf node_modules && npm ci`、`npm run lint`、`typecheck`、`test:design`、`build` 通過；`npm audit --audit-level=high` 通過（僅 7 個 moderate，來自 typescript-eslint 開發相依，非本次造成）。`docker build` 與 `server.js` 存在檢查通過；`check-image-digests.sh` 全部 61 個映像皆釘選；woodpecker exec（pull_request）`ci-frontend`（npm ci 無任何 install script 輸出）與 `ci-backend`（依序 image-digests、govulncheck）皆 EXIT 0。已把 `.gomodcache`、`frontend/node_modules` 擁有者改回。
- **未完成**：無。仍待 [OPS:post] 4.1、4.2。
- **仍靠 mock**：無。**API 契約變動**：無。
- **風險**：命中高風險檔案樣式（`**/Dockerfile`）；`.npmrc` 使 `npm ci` 不執行 script，日後新增需 script 的套件要依 `.npmrc` 註解登記白名單。

---

## integrator（Teshima）— 檢查通過

- **後端**（`backend/`）：`gofmt -l .` 無輸出；`go vet ./...` 通過；`go test -count=1 ./...` 全 ok；govulncheck v1.10.0 以 CI 映像（golang:1.26-alpine@sha256:ecb67f98…）執行為 0 個可達弱點（本機舊工具鏈會多報 39 個標準庫弱點，屬已知誤報）。
- **前端**（`frontend/`）：`npm ci`、`npm run lint`（0 error，9 warning）、`typecheck`、`test:design`、`build` 通過；`npm audit --audit-level=high` 結束碼 0；`npm config get ignore-scripts` 為 true。
- **規格**：`openspec validate sdp-213-ci-supply-chain --strict` valid；`openspec validate --specs` 30 passed。無 `spec-sync.yaml`，規格同步不適用。
- **變異測試**：CLAUDE.md 未設定指令，略過。人工驗證：複本中把 `check-image-digests.sh` 失敗路徑 `exit 1` 改 `exit 0`，測試腳本出現 9 行 FAIL（被殺死）。
- **執行驗證（專案通用）**：後端 compose 啟動，`/health` 回 `{"status":"ok","database":"up"}`；`/api/v1/articles` 200；前端 `next start` 後 `/blog/a1` 200；已停止並 `down -v`。
- **執行驗證（本次專屬）**：1 `check-image-digests.sh` OK 61 個；2 db 容器映像 `postgres:16@sha256:ce811508…`（compose 服務名為 `db`，design 寫 `postgres`，僅文字差異）；3 true；4 見上；5 woodpecker lint 8 個 workflow valid；6 `ci-backend.yaml` exec 成功，有 image-digests、govulncheck、`--ignore-unfixed`；7 `ci-frontend.yaml` exec 成功，無 postinstall／node-gyp；8 cron 事件 exec `scan-backend.yaml` 成功。無截圖觀察點。
- **核對**：`tasks.md` 除 4.1、4.2（[OPS:post]，待維運）外全勾；worktree 乾淨且與 origin 一致；前端 commit 未動後端、後端 commit 未動前端；開發 Agent 未改 proposal；無 API 變更。
- **規格免同步聲明**：無。
- **風險**：命中高風險檔案樣式（`.woodpecker/**`、`deploy/**`、`**/Dockerfile`、compose），PR 中需 user 回覆「合併」；Trivy 0.77.0 與 govulncheck 為新增關卡；本機 `scan-*` exec 需 cron metadata。
- 截圖暫存目錄：無。

---

## integrator（Teshima）— 收尾

- 重切前 SHA `OLD`：`c78171acff8b87d89fe8b1a914daa0016a9d64ff`
- 重切起點 `FROM`：`6afa1de7145b62cc8073ca64a2bc70ad94b12fe2`（無既有 PR，從分支起點重切）
- 重切後 commit：`03ae6bb` feat(ci)、`0685525` feat(backend)、`783fcdc` feat(web)、`2434052` docs、`a7bf904` docs(openspec)
- tree 比對：`git diff OLD HEAD` 為空
- PR：https://github.com/StevenShih-0402/littleduck_website/pull/36
- 附進 PR 的 review.md 備註：2 條
- 風險：命中高風險檔案樣式，PR 中需 user 回覆「合併」；待 [OPS:post] 4.1、4.2
- **收尾 HEAD**：`a7bf9049bc43f663c9d27a9c5adb42324e5274f5`

## Yasumi：rebase 衝突處理（合併衝突，user 指定）

- `git rebase origin/main` 僅 `backend/docker-compose.yml`（commit 0685525）衝突：main（SDP-211）為 db 加了 `logging: *default-logging`，本分支把 db image 釘選 digest。
- 解法：以 main 版本為準，db 的 image 換成 `postgres:16@sha256:ce81150802644ddfac1db4da9e63be6f2a3818aa6ee98a7a28838aeea65dc37a`，保留 `logging: *default-logging`，其他不動。
- 驗證：`deploy/ci/check-image-digests.sh`（61 個映像皆釘選）、`deploy/ci/test-check-image-digests.sh`（ALL PASS）、`gofmt -l .` 無輸出、`go vet ./...`、`go test ./...` 全通過；`docker compose config` 可解析且 db image 帶 digest。
- 已以 `--force-with-lease` 推送，rebase 後 HEAD 為 bab8841。
