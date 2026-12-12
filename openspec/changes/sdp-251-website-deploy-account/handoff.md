<!-- handoff.md 範本：複製到 openspec/changes/<change-id>/handoff.md。「狀態」區塊就地改值、永遠反映最新進度；下方各角色紀錄只追加，不改前面的內容。 -->
# Handoff：sdp-251-website-deploy-account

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

- **階段**：reviewing <!-- proposal | backend | frontend | integrating | reviewing | ops-pre | pr-checking | awaiting-approval | archived | ops-post -->
- **最後完成**：PR 前審查
- **下一步**：Teshima 收尾
- **暫停原因**：無
- **更新**：主對話 — 2026-12-12

## 維運紀錄

<!-- 只有 tasks.md 有 [OPS] 任務時才會用到，由主對話（/ship-issue 第 5.5、10.5 步）就地追加列；沒有維運任務就留空表。
  結果：已執行／手動完成／待手動／失敗。plan id 沒有（手動或未執行）時寫「—」。稽核紀錄以 ldops audit --run <plan id> 查。 -->

| 任務 | 角色 | 目標 | plan id | 結果 | 時間 |
|------|------|------|---------|------|------|

---

## architect（Hikaru）— 2026-12-12

- **做了什麼**：建立 proposal、design（資料流圖、切換時序圖）、ci-server delta spec、openapi.yaml（`paths: {}`）、tasks。`[BE]` 6 項（1.1–1.3 設定檔、2.1–2.3 文件與總檢查），`[FE]` 0 項，`[OPS:pre]` 3 項（全部手動），`[OPS:post]` 5 項（3.6 手動）。
- **未完成**：無。
- **風險**：
  - 命中高風險樣式 `.woodpecker/**`、`deploy/**`，整體為高風險，合併前要 user 回覆「合併」。
  - 合併即以 `website-deploy` 觸發 Staging CD：3.1–3.3 必須在合併前完成，尤其 3.3 的 GHCR 拉取與 `/opt/edge-sites` 寫入權限。
  - 與 issue 原文的差異：`from_secret` 也要換成 `website_deploy_ssh_key`（design 決策 1）；`ops/host-ops.example.toml` 沒有 `littleduck-hetzner`，不改。
  - 後端 Agent 注意：沒有 Go 程式碼，`go test`／`gofmt` 不適用；寫入範圍依主 repo CLAUDE.md 暫時放寬的後端子目錄。
- **API 契約變動**：無。
- **退回**：無。

## architect（Hikaru）修訂 — 2026-12-12

- **做了什麼**：依 user 對 6 個待確認問題的回覆修訂提案（不是退回）。
  - 文件範圍擴大：2.2 改為全面改寫 `docs/deployment-runbook.md` 中的 `deploy` 帳號；新增 2.3，處理 `docs/db-backup-runbook.md`、`docs/disk-maintenance-runbook.md`，以及 `deploy/backup/db-backup.sh`、`deploy/maintenance/journald-littleduck.conf` 的註解。原 2.3 總檢查改編號為 2.4，並加上 grep 驗證。
  - 新增 delta spec `edge-sites`、`host-disk-maintenance`（執行帳號改成 `website-deploy`；crontab 搬移前的過渡句）。
  - 3.3 註明 GHCR 拉取失敗時由 user 替 `website-deploy` 做 `docker login ghcr.io`，也註明 user 已確認帳號腳本涵蓋 `/opt/edge-sites`、`/opt/woodpecker`。
  - design 決策 4（Woodpecker 維持手動）、決策 5（文件全面改加過渡註記）改成 user 的決定。
- **未完成**：無。
- **風險**：crontab 在 SDP-253 前實際仍在 `deploy` 底下，文件與規格已加過渡註記。`[BE]` 現為 7 項（1.1–1.3、2.1–2.4）。
- **API 契約變動**：無。
- **退回**：無。

## backend（Yasumi）— 2026-12-12

- **做了什麼**：完成 `[BE]` 1.1–2.4。接續時先重跑 2.3 驗證（皆通過），再做 2.2、2.4。
- **與 tasks.md 2.2 的差異（user 決定選項 c）**：
  - runbook 第 1 節第 5 步的上傳與遠端執行指令不寫金鑰路徑，改用本機 ssh 別名 `littleduck-host-website`，並加一句說明別名的前置設定（維運任務 3.1）。原任務寫的「`-i <website-deploy 私鑰>` 與 `website-deploy@<主機>`」因此未使用。
  - 第 2 節第 2 步不再寫 `ssh-keygen -f` 的金鑰路徑，改成「檔案路徑自訂」，`--value @<私鑰檔>`；登入測試保留佔位 `<私鑰檔>` 與 `website-deploy@<主機>`。
  - 額外順手改：第 1 節第 8 步的 `ci_deploy` 改成 `website_deploy_ssh_key`；第 3 節第 6 步的共用 secret 名稱改成 `website_deploy_ssh_key`。
- **驗證**：2.2 的 grep 驗證符合預期。`ssh -i` 只剩第 2 節佔位 `<私鑰檔>` 的登入測試一行。`authorized_keys` 路徑的 grep 會被 guard-secrets hook 擋，改用 `website-deploy/.ssh` 驗證，有 1 筆。2.4：第一條 grep 只在本變更目錄（引用舊名稱的說明文字）有輸出，變更目錄外沒有；其餘 grep 無輸出；`git diff --name-only origin/main` 只有 1.1–2.3 的檔案與本變更目錄。
- **未完成**：無。無 Go 變更，未跑 `go test`／`gofmt`；無 API 與 schema 變更，`openapi.yaml` 維持 `paths: {}`。
- **風險**：命中 `.woodpecker/**`、`deploy/**`，高風險。
- **退回**：無。

## integrator（Teshima）— 檢查通過

- 無 backend/、frontend/ 變更，go／npm 檢查不適用。實際執行：
  - 1.1：舊 username／deploy_ssh_key grep 無輸出；四份 CD 各 2 處 website-deploy／website_deploy_ssh_key；`woodpecker-cli v3.20.1 lint .woodpecker/` 全部 valid。
  - 1.2：`littleduck-hetzner` 在變更目錄外無殘留；toml 四筆皆為 `littleduck-host-website`。
  - 1.3：YAML logging 斷言通過，diff 只有 log 設定與註解。
  - 2.1–2.4：各 grep 驗證皆符合預期；`sh -n db-backup.sh` 成功；shell／conf 只改註解；`git diff --name-only origin/main` 僅任務列出的檔案與本變更目錄。
  - `openspec validate sdp-251-website-deploy-account --strict` 通過；`openspec validate --specs` 34 passed。
  - 工作樹乾淨，分支與 origin 一致；無越界 commit；proposal 只有「提案」commit。
- 2.2 驗證剩第 2 節登入測試一行的 `-i <私鑰檔>`：佔位符、非實際金鑰路徑，判定可接受。
- 變異測試：不適用（design.md 目標為「無」；CLAUDE.md 亦未設定）。
- 執行驗證：通用觀察點未執行——本次無執行期程式碼變更，design.md 明確說明本機看不到差異；記為略過。無截圖觀察點。本次專屬：無（由維運任務 3.4–3.8 於合併後確認）。
- 規格免同步聲明：無（無 spec-sync.yaml）。
- 待維運：3.1–3.3 [OPS:pre]；3.4–3.8 [OPS:post]。
- 風險：命中 `.woodpecker/**`、`deploy/**`，高風險；合併前 3.1–3.3 必須完成。
