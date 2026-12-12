<!-- handoff.md 範本：複製到 openspec/changes/<change-id>/handoff.md。「狀態」區塊就地改值、永遠反映最新進度；下方各角色紀錄只追加，不改前面的內容。 -->
# Handoff：sdp-252-website-deploy-key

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
- **下一步**：合併（[OPS:post] 2.2 於合併後由主對話執行）
- **暫停原因**：無
- **更新**：主對話 — 2026-12-12

## 維運紀錄

<!-- 只有 tasks.md 有 [OPS] 任務時才會用到，由主對話（/ship-issue 第 5.5、10.5 步）就地追加列；沒有維運任務就留空表。
  結果：已執行／手動完成／待手動／失敗。plan id 沒有（手動或未執行）時寫「—」。稽核紀錄以 ldops audit --run <plan id> 查。 -->

| 任務 | 角色 | 目標 | plan id | 結果 | 時間 |
|------|------|------|---------|------|------|
| 2.1 | service-ops | woodpecker | p-20261212-142447-7dda | 已執行 | 2026-12-12 14:37 |

---

## architect（Hikaru）— 2026-12-12

- **做了什麼**：建立變更目錄。內容：proposal、design（資料流圖 1 張、維運時序圖 1 張；沒有前後端互動，前後端時序圖省略並寫明理由；執行驗證觀察點「無」；變異測試目標「無」）、delta spec（`ci-server` ADDED 1 項需求、4 個情境）、`openapi.yaml`（`paths: {}`）、tasks（`[BE]` 2 項（只改 `docs/`）、`[FE]` 0 項、`[OPS:pre]` 1 項、`[OPS:post]` 1 項）。Linear SDP-252 補上 `code: website-deploy-key`。
- **未完成**：無。
- **待確認問題**：
  1. **文件任務 1.1、1.2 由誰改**：`docs/` 不在後端 Agent 的寫入範圍（CLAUDE.md「後端子目錄」只有 `backend/`）。建議 A：派 Yasumi 前，主對話把主 repo `CLAUDE.md` 的「後端子目錄」暫時改成 `backend/、docs/`，完成後改回（SDP-254、SDP-168 的做法）。或 B：主對話自己改 `docs/` 並勾選任務，不派 Yasumi。見 design.md 決策 4。
- **風險**：
  - 只改 `docs/`，風險分級為**低**，不命中高風險檔案樣式。
  - 2.1 `[OPS:pre]` 是 L2，要 user 核准；必須在開 PR 前完成（理由見 design.md 決策 2）。
  - 新私鑰是否配得上主機公鑰，本次無法由 Agent 驗證；建議 user 核准 2.1 前在本機以 `ssh -i <私鑰檔> -o IdentitiesOnly=yes website-deploy@<主機> 'echo ok'` 測一次。
  - SDP-251 可能改到同兩份文件，建議本 issue 先合併。
- **API 契約變動**：無。
- **退回**：無。


---

## backend（Yasumi）— 2026-12-12

- **做了什麼**：1.1 更新 `docs/cicd.md`（說明段、表格新增 `website_deploy_ssh_key` 並註記 `deploy_ssh_key` 過渡期、過渡期段、「共 11 個」、建立範例與 `stdin_secret` 說明）；1.2 更新 `docs/deployment-runbook.md`（第 2 步加註與本機登入確認指令、舊 secret 名單加入新 secret 並註明不在此步刪 `deploy_ssh_key`）。
- **驗證**：兩項任務的 grep 驗證皆通過（`website_deploy_ssh_key` 在 cicd.md 4 行、`共 11 個` 有輸出、兩份文件無私鑰標頭）。沒有 Go 程式碼變更，依 tasks.md 略過 `go test`、`gofmt`；無 migration、無 schema 變更。
- **未完成**：無（[OPS] 任務 2.1、2.2 未碰）。
- **風險**：寫入 `docs/` 依 user 同意暫時放寬主 repo CLAUDE.md 後端子目錄；worktree 內 CLAUDE.md 仍是 `backend/`，主對話完成後記得把主 repo 改回。
- **API 契約變動**：無（openapi.yaml 為 `paths: {}`，不需定稿）。

---

## integrator（Teshima）— 檢查通過

- **backend/**：`go test ./...` 全 ok；`gofmt -l .` 無輸出；`go vet ./...` 通過；`govulncheck@v1.10.0` 退出 3（標準庫 43 項，本機工具鏈較舊，以 CI 為準；非本次變更造成）。無 migration／schema 變更。
- **frontend/**：`npm ci`、`npm run test:design`（70 pass）、`npm run lint`（0 errors, 9 既有 warnings）、`npm run typecheck`、`npm run build` 通過；`npm audit --audit-level=high` 僅 7 項 moderate。
- **規格**：`openspec validate sdp-252-website-deploy-key --strict` 有效；`openspec validate --specs` 34 passed。無 `spec-sync.yaml`，不適用。
- **文件驗證**：`grep -c website_deploy_ssh_key docs/cicd.md` = 4；「共 11 個」存在；runbook 兩處命中、`website-deploy@<主機>` 存在；兩份文件無私鑰標頭。
- **執行驗證（通用）**：health `{"status":"ok","database":"up"}`、`/api/v1/articles` 200、`/blog/a1` 200；已停止並清除。本次專屬：無。截圖觀察點：無。
- **變異測試**：不適用（本次無關鍵模組）。
- **邊界**：BE commit 只動 `docs/cicd.md`、`docs/deployment-runbook.md`、變更目錄（user 同意暫時放寬）；`proposal.md` 只有提案 commit。
- **待維運**：2.1 [OPS:pre]、2.2 [OPS:post]。
- **規格免同步聲明**：無。
- **風險**：低（只改 docs）；新私鑰是否配得上主機公鑰無法由 Agent 驗證。

## integrator（Teshima）— 收尾

- 重切前 SHA（OLD）：`6803b1865fc1104f7552efadddb6ae0f2dc68647`
- 重切起點（FROM）：`2cb6d4090c53b36198ce1b0df34035ac39146cde`
- 重切後 commit：`65f9cca docs(ci): 新增 website_deploy_ssh_key 部署金鑰說明`、`43ac2f3 docs(openspec): 新增 SDP-252 變更提案、設計與交接紀錄`
- tree 比對：`git diff OLD HEAD` 為空
- PR：https://github.com/StevenShih-0402/littleduck_website/pull/51
- 附進 PR 的 review.md 備註：2 條
- 風險：無新增；tasks.md 檢查後只有 [OPS:pre] 2.1 行被勾選
- **收尾 HEAD**：`43ac2f36cbbdcf10d9662f672f9b3a4e01990a6c`

---

## 主對話 — CI 退回（2026-12-12）

- **退回**：退回後端（Yasumi），原因 CI 失敗，第 1 次
- 失敗的 check：`ci/woodpecker/pr/ci-backend`（pipeline 135，https://ci.stevenshih-littleduck.com/repos/1/pipeline/135/1）的 `govulncheck` 步驟；`ci-frontend` 通過。
- 原因（主對話本機以 govulncheck@v1.10.0 重現）：main 上既有的程式碼被新公布的弱點命中，與本 PR 的文件改動無關：
  - `golang.org/x/net v0.62.0`（backend/go.mod 間接相依）：GO-2026-7052、GO-2026-7051，修正於 v0.64.0。
  - CI 映像 `golang:1.26-alpine@sha256:ecb67f98…` 為 Go 1.26.11：GO-2026-7049、GO-2026-7037 等標準庫弱點修正於 1.26.12。
- user 決定在本 PR 內修正（升級 x/net、Go 映像換成 1.26.12 並更新 digest 釘選）；寫入範圍經 user 同意暫時放寬為 `backend/、.woodpecker/、deploy/ci/`。變更會命中高風險樣式（`.woodpecker/**`、`**/Dockerfile`），整體風險改判為高。

## 後端（Yasumi）— CI 退回第 1 次修正

- `backend/go.mod`／`go.sum`：`golang.org/x/net` v0.62.0 → v0.64.0（`go get` + `go mod tidy`，連帶 crypto v0.60.0、mod v0.42.0、sync v0.25.0、sys v0.50.0、text v0.44.0、tools v0.52.0；皆間接相依，`go` 行未變）。
- Go 映像：`golang:1.26-alpine` 以 `docker buildx imagetools inspect` 實取，現為 Go 1.26.12，digest `sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd`；已換掉 `.woodpecker/ci-backend.yaml`（4 處）與 `backend/Dockerfile`（1 處）。`deploy/ci/test-check-image-digests.sh` 只用假 digest 測試資料，無需改。舊 digest 已無殘留（archive 除外）。
- 驗證（在 golang:1.26-alpine@sha256:d8fb4fff… 容器內，go1.26.12）：`go test ./...` 全 ok；`govulncheck@v1.10.0 ./...` No vulnerabilities found。本機：`gofmt -l .` 無輸出、`go vet ./...` 通過；`deploy/ci/test-check-image-digests.sh` ALL PASS；`deploy/ci/check-image-digests.sh` OK: 62。
- openapi.yaml：無欄位變更。schema：無變更。
- 風險：高（命中 `.woodpecker/**`、`**/Dockerfile`）。

---

## integrator（Teshima）— 檢查通過（CI 退回第 1 次修正後）

- **風險等級：高**（命中高風險樣式 `.woodpecker/**`、`**/Dockerfile`；寫入範圍為 user 同意的暫時放寬，主 repo CLAUDE.md 已改回 `backend/`）。
- **backend/**：`go test ./...` 全 ok；`gofmt -l .` 無輸出；`go vet ./...` 通過；govulncheck 在 `golang:1.26-alpine@sha256:d8fb4fff…`（go1.26.12）容器內執行 `go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...` → No vulnerabilities found（本機 go1.26.0 較舊，以此為準）。無 migration／schema 變更。
- **deploy/ci**：`test-check-image-digests.sh` ALL PASS；`check-image-digests.sh` OK: 62。
- **frontend/**：`npm ci`、`test:design`（70 pass）、`lint`（0 errors, 9 既有 warnings）、`typecheck`、`build`、`npm audit --audit-level=high` 皆通過。
- **規格**：`openspec validate sdp-252-website-deploy-key --strict` 有效；`openspec validate --specs` 34 passed。
- **執行驗證（通用）**：後端以新 Dockerfile 映像 build 成功；health `{"status":"ok","database":"up"}`、`/api/v1/articles` 200、`/blog/a1` 200；已停止並清除。本次專屬：無。截圖觀察點：無。
- **變異測試**：不適用（本次無關鍵模組）。
- **tasks 核對**：除 `[OPS:post]` 2.2 外皆勾選；worktree 乾淨、與 origin 一致；`proposal.md` 未被開發 Agent 修改。
- **待維運**：2.2 [OPS:post]（合併後）。
- **規格免同步聲明**：無。
- **風險**：整體高風險，合併前需 user 回覆「合併」；CI 結果仍待重新推送後的 pipeline 確認。

---

## integrator（Teshima）— 收尾（CI 退回第 1 次修正後，第 2 次）

- 重切前 SHA `OLD`：`2e127b4b37438d3a620078ffd8be573d2b368af9`；重切起點 `FROM`：`43ac2f36cbbdcf10d9662f672f9b3a4e01990a6c`（上次收尾 HEAD，之前的 commit SHA 不變）。
- 重切後 commit：`bcfada1` fix(deps) 升級 x/net 並釘選 Go 1.26.12 映像；`bf09209` docs(openspec) 記錄 CI 退回修正與 PR 前審查第 2 輪。
- tree 比對：`git diff OLD HEAD` 為空。已以 `--force-with-lease=<branch>:OLD` 推送。
- PR：https://github.com/StevenShih-0402/littleduck_website/pull/51（內文已補 CI 修正與高風險說明；PR 備註 2 條沿用）。
- 風險：高（命中 `.woodpecker/**`、`**/Dockerfile`），合併前需 user 回覆「合併」；CI 待重新推送後的 pipeline 確認；`[OPS:post]` 2.2 合併後執行。
- **收尾 HEAD**：`bf0920984cca55deac2e26fd509b2ffbdc6920d9`


## integrator（Teshima）— 歸檔 — 2026-12-12

- 前置：PR 中檢查已通過、user 已回覆合併（高風險）。
- 規格同步：delta ci-server 的 ADDED requirement 已寫入 openspec/specs/ci-server/spec.md；openspec validate --specs 34 passed。
- 已歸檔至 openspec/changes/archive/2026-12-12-sdp-252-website-deploy-key/。
- tasks.md 2.2 [OPS:post] 維持未勾選，合併後由主對話執行。
