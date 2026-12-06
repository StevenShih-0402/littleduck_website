# 程式碼審查：sdp-211-container-hardening

## 第 1 輪 — PR 前 — 2026-12-06

- **範圍**：origin/main...HEAD（第 1 輪）
- **已審到**：6db12bf445fff87fbec7ab3ad60a8793f51558fe
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：`backend/Dockerfile`、`backend/docker-compose.yml`、`backend/docker-compose.prod.yml`、`backend/docker-compose.staging.yml`、`deploy/web/docker-compose.prod.yml`、`deploy/web/docker-compose.staging.yml`

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | reviewer | 中 | 高 | `openspec/changes/sdp-211-container-hardening/design.md:176-199`、`tasks.md:25`（4.1） | backend-deployment › 容器 log 輪替 › 重啟後 log 仍在 | 執行驗證觀察點與 `[OPS:post]` 4.1、4.2 都沒有「`docker restart` 後 `docker logs` 仍見重啟前 log」的驗證；runbook 寫了 restart 後保留但無實測。json-file 一般如此運作，實際出錯機率低，屬漏測 | PR 備註：4.1 執行時補一步 `docker restart` 後 `docker logs` 確認 |
| 2 | BE | reviewer | 低 | 高 | `backend/docker-compose.prod.yml:60`、`backend/docker-compose.staging.yml`（db 的 `logging`）；`deploy/ci/remote-deploy.sh:24`；`docs/deployment-runbook.md:300` | 無 | `remote-deploy.sh` 跑不指定服務的 `docker compose up -d`，db 加了 `logging:` 後設定雜湊改變，合併後首次 Staging 部署與首次 Production Deploy 都會重建 db 容器，造成短暫資料庫停機（資料在 volume，不遺失）。proposal／design 沒點出，runbook:300 寫「資料庫容器維持運作，不會被重建」（回滾段）；design Migration Plan 第 4 步若連 compose 一起退，db 會再重建 | PR 備註：Production Deploy 排在可接受短暫停機的時段；回滾只換映像、不退 compose |

- **結果**：通過

## 第 2 輪 — PR 中 — 2026-12-06

- **範圍**：origin/main...HEAD（PR 中第 1 輪）
- **已審到**：8ff08187b8620012f410b010a57d3ce8cb50d615（收尾 HEAD）
- **審查指令**：
  - PR 中：CI 全綠（`ci/woodpecker/pr/ci-backend`、`ci/woodpecker/pr/ci-frontend`）；`/code-review high /home/steven/side_projects/littleduck_website/wt/sdp-211-container-hardening origin/main...HEAD`；/security-review 已跑（`cd <wt> && claude -p "/security-review"`，無高信心弱點）；reviewer 評定模式（已派）
- **高風險檔案**：`backend/Dockerfile`、`backend/docker-compose.yml`、`backend/docker-compose.prod.yml`、`backend/docker-compose.staging.yml`、`deploy/web/docker-compose.prod.yml`、`deploy/web/docker-compose.staging.yml`
- **風險等級**：高 — 命中高風險檔案樣式 `**/Dockerfile`、`backend/docker-compose*.yml`、`deploy/**`；非破壞性 API 變更；/security-review 無成立發現

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | /code-review | — | — | `backend/docker-compose.prod.yml:60`、`backend/docker-compose.staging.yml`、`docs/deployment-runbook.md`（第 6 節） | 無 | 首次部署重建 db 容器、runbook 回滾段不符 | 不成立：與第 1 輪 #2 重複 |
| 2 | BE | /code-review | — | — | `deploy/web/docker-compose.prod.yml:25`、`deploy/web/docker-compose.staging.yml` | frontend-delivery › log 無 EROFS | `/blog/[id]` 可能寫 prerender cache 到 `.next/server/app`（不在 tmpfs） | 不成立：`/blog/[id]` 是 `"use client"`、無 `generateStaticParams`／`revalidate`；主對話查 build 產出的 `prerender-manifest.json`，`dynamicRoutes` 為空、routes 只有 `/blog`，不會寫 prerender cache |
| 3 | BE | /code-review | — | — | `deploy/web/docker-compose.{prod,staging}.yml`、`docs/deployment-runbook.md` | CLAUDE.md 寫入範圍 | 後端 Agent 寫了 backend/ 以外的檔案 | 不成立：流程規則非程式碼缺陷；user 已核准（design D7），handoff.md 已記錄例外 |

- **結果**：通過
