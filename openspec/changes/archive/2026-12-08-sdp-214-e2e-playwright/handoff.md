<!-- handoff.md 範本：複製到 openspec/changes/<change-id>/handoff.md。「狀態」區塊就地改值、永遠反映最新進度；下方各角色紀錄只追加，不改前面的內容。 -->
# Handoff：sdp-214-e2e-playwright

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
- **最後完成**：歸檔（修正後重走流程，歸檔已於 c412e43 完成；user 已回覆合併）
- **下一步**：合併
- **暫停原因**：無
- **更新**：integrator（Teshima）— 2026-12-08

## 維運紀錄

<!-- 只有 tasks.md 有 [OPS] 任務時才會用到，由主對話（/ship-issue 第 5.5、10.5 步）就地追加列；沒有維運任務就留空表。
  結果：已執行／手動完成／待手動／失敗。plan id 沒有（手動或未執行）時寫「—」。稽核紀錄以 ldops audit --run <plan id> 查。 -->

| 任務 | 角色 | 目標 | plan id | 結果 | 時間 |
|------|------|------|---------|------|------|

---

## architect（Hikaru）— 2026-12-06 22:00

- **做了什麼**：讀 SDP-214 與相關程式碼（Turnstile middleware 與 siteverify、功能開關、限流與登入封鎖、留言與付款 service、前台 Turnstile 元件、FeatureGate、贊助視窗、runtime-config、CSP、Woodpecker CI），建立 proposal／specs（新 capability `e2e-testing`）／design（資料流圖、時序圖、執行驗證觀察點 5 項、變異測試目標「無」）／openapi.yaml（`paths: {}`）／tasks（[BE] 2、[FE] 5、[OPS] 0）。
- **未完成**：無。
- **風險**：
  - 新增 `backend/docker-compose.e2e.yml` 命中高風險樣式 `backend/docker-compose*.yml`，整個變更為高風險，合併前要 user 回覆「合併」。
  - e2e 需要連外網路（Cloudflare Turnstile 腳本與 siteverify），也要先 `npx playwright install chromium`。
  - 模擬 IP（`X-Forwarded-For`）隔離限流依賴預設 `TRUSTED_PROXIES` 信任 Docker 閘道；做不到時依 design.md D4 的退路處理，不得改成放寬後端限流。
- **API 契約變動**：無。
- **退回**：無。
- **待確認問題**：
  1. 是否在本 issue 把 e2e 接進 Woodpecker CI？提案預設**不接**，只做本機（issue 的驗證條件為「CI 或本機」）。若要接：`.woodpecker/ci-e2e.yaml`、`docs/cicd.md`、根目錄 `CLAUDE.md`（檢查指令、層層把關的 check 名稱）都不在任何開發 Agent 的寫入範圍，需要 user 決定由誰改；branch protection 要把新 check 設為必要時要加 `[OPS:pre][service-ops] github` 任務；所有金鑰是公開測試值，不需要新增 secret。建議另開 issue。

---

## backend（Yasumi）— 2026-12-06 23:10

- **做了什麼**：新增 `backend/docker-compose.e2e.yml`（db tmpfs、api 18090 固定通過 secret、api-ts-fail 18091 固定失敗 secret，兩者共用一個 build 映像 `ld-e2e-api`、皆有 healthcheck）；`backend/README.md` 新增「e2e 測試環境」一節。
- **驗證**：`up -d --build --wait` 成功；兩埠 `/health` 皆 `{"status":"ok","database":"up"}`；啟用 `turnstile` 後帶 dummy token 的 `POST /api/v1/comments`：18090 回 201、18091 回 403 `TURNSTILE_FAILED`；`down -v` 後無殘留容器。`gofmt -l .` 無輸出、`go vet ./...`、`go test ./...` 全過。
- **未完成**：無。
- **風險**：compose 檔命中高風險樣式 `backend/docker-compose*.yml`。api 留言成功回 201（狀態 pending）。
- **API 契約變動**：無（`openapi.yaml` 維持 `paths: {}`，無需定稿）。無 schema 變更。
- **退回**：無。

---

## frontend（Fujimori）— 2026-12-07 01:10

- **做了什麼**：
  - 2.1：加入 `@playwright/test`（^1.65.2）與 scripts `e2e:env:up`／`e2e:env:down`／`e2e`；`.gitignore`、`.dockerignore`、`eslint.config.mjs` globalIgnores、`jsconfig.json` include 依 design.md D8 調整。
  - 2.2：`playwright.config.mjs`（chromium、單 worker、webServer `next start -p 3200`）、`e2e/fixtures.mjs`（模擬 IP、管理員 API、開關開場／收場還原、固定失敗 site key、轉給 18091、攔截綠界、`holdTurnstileScript`／`gotoHeld`）、`e2e/README.md`。
  - 3.1～3.3：`admin-login`（7）、`comments`（15，含管理員預覽）、`sponsor`（6，含管理員預覽），共 28 個測試。沒有改任何元件，定位器全用角色、placeholder、文字。
- **與 design.md 的差異**：
  1. 模擬 IP 改用 IPv6 文件網段 `2001:db8::/32` 的隨機位址，不用 IPv4 TEST-NET。原因：TEST-NET 只有幾百個位址，環境不拆連續重跑時會撞到上一輪已被封鎖或限流的 IP；後端對 IPv6 的 `X-Forwarded-For` 運作正常且各 IP 互相隔離（已由封鎖不外溢測試驗證）。
  2. 「取得 token 前」的狀態以 `holdTurnstileScript` 暫時擋住 Cloudflare 腳本來穩定觀察。腳本被擋時 `load` 事件不觸發，這類測試用 `gotoHeld`（`domcontentloaded` 後等 `/api/v1/features` 回應）導覽；首次重跑曾因此 `page.goto` 逾時一次，已修正。
  3. `next start` 會印出 `output: standalone` 警告，不影響執行，README 已註明。
- **執行結果**（`frontend/`）：
  - `npm run e2e`：環境不拆連跑兩次、拆掉重建後再跑一次，三次皆 28 passed、0 failed、0 flaky；耗時 144s、132s、126s。三次後 `curl localhost:18090/api/v1/features` 為預設值（sponsor、guestbook、article_comments 為 true；sponsor_payment、turnstile 為 false）。環境已 `down -v`，無殘留容器。
  - `npm run lint` 0 error（9 個 warning 為既有的 `no-img-element`）、`npm run typecheck` 通過、`npm run test:design` 49 pass、`npm run build` 成功、`npm audit --audit-level=high` exit 0（只有 moderate）。
- **未完成**：無。
- **風險／備註**：
  - e2e 需要外網（Cloudflare Turnstile 腳本與 siteverify）與 `npx playwright install chromium`；離線時 Turnstile 相關測試會失敗。
  - 只在本機執行，未接 CI（user 已確認）。
  - 「sponsor_payment 停用時看不到浮動按鈕」是負向斷言，以等待 `/api/v1/features` 回應後再斷言降低誤判。
- **仍靠 mock 的部分**：無（打真正後端與 Cloudflare 測試端點；只有綠界 stage 依設計攔截）。
- **API 契約變動**：無。**退回**：無。


---

## integrator（Teshima）— 檢查通過

- **後端**（`backend/`）：`gofmt -l .` 無輸出；`go vet ./...` 通過；`go test ./...` 全部 ok。
- **前端**（`frontend/`）：`npm ci`；`npm run lint` 0 error（9 個既有 warning）；`npm run typecheck` 通過；`npm run test:design` 49 pass、0 fail；`npm run build` 成功；`npm audit --audit-level=high` exit 0。
- **規格**：`openspec validate sdp-214-e2e-playwright --strict` valid；`openspec validate --specs` 30 passed。
- **migration**：無 schema 變更，不適用。**變異測試**：不適用（design.md 目標為「無」；CLAUDE.md 亦未設定）。
- **執行驗證（專案通用）**：後端 18080 `/health` 為 `{"status":"ok","database":"up"}`；`/api/v1/articles` 200；前端 3100 `/blog/a1` 200；已停止並 `down -v`。
- **執行驗證（本次專屬）**：1) e2e 環境起來，18090、18091 `/health` 皆 ok；2) `npm run e2e -- --reporter=line` exit=0、28 passed（三個 spec 都有）；3) 不拆環境再跑一次 exit=0、28 passed；4) `/api/v1/features` 為 turnstile、sponsor_payment=false，sponsor、guestbook、article_comments=true；5) 拆除後 `ld-e2e` 容器數 0。無截圖觀察點。
- **核對**：tasks 無未勾選項；無維運任務；wip commit 無越界；proposal.md 未被開發 Agent 改動；worktree 乾淨且與 origin 一致；無 `openspec/spec-sync.yaml`，規格同步不適用。
- **風險**：compose 檔命中高風險樣式，整個變更為高風險；e2e 需外網與 chromium。
- **退回**：無。

---

## integrator（Teshima）— 收尾

- 重切前 SHA `OLD`：`73ad77931c71f1ca5d29515ef5435ac39f800d97`；重切起點 `FROM`：`6afa1de7145b62cc8073ca64a2bc70ad94b12fe2`
- 重切後 commit：
  - `a2cb421` docs(openspec): 提案、規格與交接紀錄
  - `805e666` feat(api): e2e 專用 docker-compose 與環境說明
  - `d538c2b` feat(web): Playwright e2e 測試
- tree 比對：`git diff OLD HEAD` 為空。已 `--force-with-lease` 推送。
- PR：https://github.com/StevenShih-0402/littleduck_website/pull/35
- 附進 PR 的 review.md 備註：2 條（皆 FE，comments.spec.mjs）
- 風險：compose 檔命中高風險樣式，整個變更為高風險（需 user 回覆「合併」）。
- **收尾 HEAD**：`d538c2b930ef36f1b6652ae7bfd5c3f71f0ce6ac`

---

## 退回（合併隊列 CI）— 2026-12-08

- **來源**：合併隊列 CI `ci/woodpecker/pr/ci-backend` 的 image-digests 檢查失敗（`backend/docker-compose.e2e.yml:9` ld-e2e-api、`:42` postgres:16 未釘選 digest），user 指示修正。後端退回第 1 次。

## backend（Yasumi）— 2026-12-08

- **做了什麼**：只改 `backend/docker-compose.e2e.yml`：db 映像改為 `postgres:16@sha256:ce81150802644ddfac1db4da9e63be6f2a3818aa6ee98a7a28838aeea65dc37a`（同 backend/docker-compose.yml）；移除 `image: ld-e2e-api`，api 與 api-ts-fail 透過共用錨點各自 `build: .`（第二次建置走快取）。
- **引用檢查**：backend/README.md、frontend/e2e/README.md、frontend/package.json 皆無 `ld-e2e-api` 引用，前端無需更動。
- **驗證**：`sh deploy/ci/check-image-digests.sh` exit 0（62 個皆釘選）；e2e compose up --build --wait 成功，18090、18091 `/health` 皆 ok，down -v 後無殘留容器；`gofmt -l .` 無輸出、`go vet ./...`、`go test ./...` 全通過。
- **openapi.yaml／schema**：無變動。

---

## integrator（Teshima）— 檢查通過（後端退回第 1 次修正後重驗）

- **後端**（`backend/`）：`gofmt -l .` 無輸出；`go vet ./...` 通過；`go test ./...` 全部 ok。`govulncheck` 只報標準庫弱點（本機 go1.26.0 較舊，未動 Go 程式碼，以 CI 為準）。
- **前端**（`frontend/`）：`npm ci`；`npm run lint` 0 error（9 個既有 warning）；`npm run typecheck` 通過；`npm run test:design` 49 pass、0 fail；`npm run build` 成功；`npm audit --audit-level=high` exit 0。
- **映像 digest**：`sh deploy/ci/check-image-digests.sh` exit 0（62 個皆已釘選）。
- **規格**：`openspec validate --specs` 32 passed、0 failed（change 已歸檔，無 active change 可 --strict）。
- **變異測試**：不適用（design.md 目標為「無」）。migration：無 schema 變更，不適用。
- **執行驗證（專案通用）**：18080 `/health` 為 `{"status":"ok","database":"up"}`；`/api/v1/articles` 200；3100 `/blog/a1` 200；已停止並 `down -v`。
- **執行驗證（本次專屬）**：1) e2e 環境起來，18090、18091 `/health` 皆 ok；2) `npm run e2e -- --reporter=line` exit=0、28 passed（admin-login 7、comments 15、sponsor 6）；3) 不拆環境再跑 exit=0、28 passed；4) `/api/v1/features` 為 turnstile、sponsor_payment=false，sponsor、guestbook、article_comments=true；5) 拆除後 `ld-e2e` 容器 0。無截圖觀察點。完整輸出：`/tmp/claude-1000/s/766481034346/scratchpad/e2e-run1.log`、`e2e-run2.log`。
- **風險**：compose 檔命中高風險樣式（整個變更為高風險）；e2e 需外網與 chromium。
- **規格免同步聲明**：無（無 `openspec/spec-sync.yaml`）。
- **退回**：無（本次為合併隊列 CI 觸發的後端退回第 1 次，已修正）。

---

## integrator（Teshima）— 收尾（第 2 次，合併隊列 rebase 與 CI 修正後）

- 重切前 SHA `OLD`：`d4ef89367365c97dd7862b50748b9b6936bd5417`；重切起點 `FROM`：`c412e43`（rebase 後的歸檔 commit；上次收尾 HEAD `d538c2b` 已不是祖先，其 rebase 後對應為 `269868f`，其後的 commit 已在遠端，SHA 保持不變）
- 重切後 commit：
  - `b92d8d3` fix(api): e2e compose 映像釘選 digest（SDP-214）
  - `bade1b8` docs(openspec): 記錄 SDP-214 檢查與 PR 前審查第 2 輪結果
- tree 比對：`git diff OLD HEAD` 為空。已 `--force-with-lease=improvement/SDP-214-e2e-playwright:d4ef893` 推送。
- PR：https://github.com/StevenShih-0402/littleduck_website/pull/35
- 附進 PR 的 review.md 備註：2 條（沿用上次，皆 FE，comments.spec.mjs）；第 2 輪審查無新發現。
- 風險：compose 檔命中高風險樣式，整個變更為高風險（需 user 回覆「合併」）。
- **收尾 HEAD**：`bade1b8ece867a52a2a3fcfd2fdc1fb2d2c72653`

---

## integrator（Teshima）— 合併前檢查

- 修正後重走流程，歸檔已於 c412e43 完成；狀態由 awaiting-approval 改為 archived（下一步「合併」），與 `.linear.md` 的 `stage: archived` 一致。
- 主幹 `origin/main`（a9d6dcc）未前進，無需 rebase。
- 重跑結果：後端 gofmt 無輸出、go vet、go test -count=1 全過；`sh deploy/ci/check-image-digests.sh` OK（62 個映像皆已釘選 digest）；前端 test:design、lint、typecheck、build、npm audit 全過。
- 執行驗證：通用三點（health、articles 200、blog/a1 200）通過；本次專屬：e2e 環境兩個後端 health 皆 ok，e2e 兩輪各 28 passed、exit=0、無 flaky，features 已還原，拆除後殘留容器 0。
- 完整輸出：/tmp/ld-merge-pZzY/
