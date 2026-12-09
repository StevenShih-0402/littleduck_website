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
