<!--
  review-template.md 範本：一個 change 一份，前後端的發現都記在這裡，以「端」欄區分。
  只追加：每輪審查加一節「第 N 輪」，不改寫前面的輪次。
  review-diff.patch 是審查用的暫存 diff，已列入 .gitignore，不進 commit。
-->
# 程式碼審查：sdp-254-staging-htpasswd-move

## 第 1 輪 — PR 前 — 2026-12-10

- **範圍**：origin/main...HEAD（第 1 輪）
- **已審到**：91ba363
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：`deploy/edge/api-staging.conf.template`、`deploy/edge/web-staging.conf.template`、`deploy/edge/install-sites.sh`、`deploy/edge/test-install-sites.sh`、`deploy/edge/test-staging-auth.sh`（命中 `deploy/**`）

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | reviewer | 中 | 中 | docs/deployment-runbook.md:392 | tasks 2.1（回滾方式）；design.md Migration Plan › Rollback | 刪舊檔後的回滾步驟只寫「把新檔複製回 `/opt/edge-sites` 再 revert」，沒寫擁有者與權限（design.md:156 有寫 `chmod 644`）。新檔權限以 `--reference` 套自 mygo 的 `staging.htpasswd`，若為不給 other 讀的模式（如 0640），root `cp` 回去會是 `root:root` 且模式照舊，Nginx worker 讀不到，revert 後兩個 Staging 站台回 500 | PR 備註 |
| 2 | BE | reviewer | 低 | 中 | docs/deployment-runbook.md:385-386；tasks.md 3.1 | staging-access › 帳密檔放在秘密專用目錄（MUST 讓 Nginx 讀得到）；design.md Goals | 合併前確認步驟以 root 跑 `docker exec … test -f`，只證明檔案存在、不證明 worker 可讀；同份 runbook「上線前」第 1 步用的是 `docker exec -u nginx … test -r`。權限套錯時要等合併後 CD 的 smoke 才會發現，期間 Staging 回 500 | PR 備註（執行 3.1 時主對話會另請 user 加跑 `-u nginx test -r`） |
| 3 | BE | reviewer（評估 Teshima 判定） | — | — | design.md:164 vs tasks.md:22；docs/deployment-runbook.md:378、382、390 | design.md 執行驗證觀察點 3、tasks 2.1 | 觀察點 3 預期「無輸出」，但 3 行命中都在 runbook 搬移小節，為 tasks 2.1 明文允許的必要舊路徑 | 不成立：觀察點寫得太寬，不是實作問題；deploy/edge 與 cicd.md 皆無命中 |

- **結果**：通過

## 第 2 輪 — PR 中 — 2026-12-10

- **範圍**：origin/main...HEAD（PR 中第 1 輪）
- **已審到**：ba27b0f942d272472c1ee65b4e1028ee6ff9a2ac（收尾 HEAD）
- **審查指令**：
  - PR 中：CI 全綠（`ci/woodpecker/pr/ci-backend`、`ci/woodpecker/pr/ci-frontend`）；`/code-review high /home/steven/side_projects/littleduck_website/wt/sdp-254-staging-htpasswd-move origin/main...HEAD`；/security-review 已跑（`claude -p "/security-review"`，無發現）；reviewer 評定模式（已派）
- **高風險檔案**：`deploy/edge/api-staging.conf.template`、`deploy/edge/web-staging.conf.template`、`deploy/edge/install-sites.sh`、`deploy/edge/test-install-sites.sh`、`deploy/edge/test-staging-auth.sh`
- **風險等級**（只有 PR 中）：高 — 命中高風險檔案樣式 `deploy/**`；無破壞性 API 變更；/security-review 無成立發現

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | /code-review | 中 | 高 | deploy/edge/install-sites.sh:45-47 | edge-sites › 安裝前在容器內檢查帳密檔；design.md Non-Goals／Risks | 檢查以容器 root `test -f`，只證明存在；權限讓 worker（uid 101）讀不到時 `test -f`、`nginx -t` 皆過，reload 後兩個 Staging 站台 500，靠 smoke 才發現。舊有邏輯（本次只改註解），3.1 已確認 worker 可讀，本次合併不觸發 | PR 備註（建議另開 issue 改 `docker exec -u nginx … test -r`） |
| 2 | BE | /code-review | 中 | 高 | docs/deployment-runbook.md:346-347 | tasks 2.1（上線前第 1 步、輪替） | `$(… docker run … mkpasswd …)` 失敗時雜湊為空，`>` 仍把帳密檔覆寫成 `user:`，輪替時所有人無法登入 Staging | PR 備註（建議先產生到變數、檢查 `$6$` 開頭，寫暫存檔再 mv） |
| 3 | BE | /code-review | 低 | 高 | docs/deployment-runbook.md:382-386 | tasks 2.1（搬移小節）、tasks 3.1 | 搬移指令沒有 `set -e`（tasks 3.1 有）；`chown`／`chmod --reference` 失敗時仍印出「容器內可見新帳密檔」（cp 失敗的部分不成立） | PR 備註 |
| 4 | BE | /code-review | — | — | docs/deployment-runbook.md:385-386 | — | 搬移步驟只以 root `test -f` 驗證 | 不成立：與第 1 輪 #2 重複 |
| 5 | BE | /code-review | — | — | docs/deployment-runbook.md:392 | — | 刪舊檔後回滾沒寫設定權限 | 不成立：與第 1 輪 #1 重複 |
| 6 | BE | /code-review | 低 | 高 | docs/deployment-runbook.md:349 vs 353 | tasks 2.1（上線前第 1 步） | 第 353 行「root 一定讀得到，檢查無意義」與第 349 行 cap_drop: ALL 說明矛盾（root 無 CAP_DAC_OVERRIDE），容易讓維運誤以為 root `test -f` 可當讀取檢查 | PR 備註 |

- **結果**：通過
