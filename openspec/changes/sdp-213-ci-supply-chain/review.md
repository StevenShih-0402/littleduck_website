<!--
  review.md：由 /ship-issue 主對話寫入（代 reviewer、內建 /code-review 與 /security-review）。只追加：每輪審查加一節「第 N 輪」，不改寫前面的輪次。
  「已審到」是下一輪增量審查的起點：PR 前寫審查當下的 HEAD SHA；PR 中寫該輪的收尾 HEAD（handoff.md 收尾紀錄的值）。
-->
# 程式碼審查：sdp-213-ci-supply-chain

## 第 1 輪 — PR 前 — 2026-12-07

- **範圍**：origin/main...HEAD（第 1 輪）
- **已審到**：7b84939616404ae31788ca3e1dcf9877c0e646ee
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：`.woodpecker/**`、`deploy/**`、`backend/Dockerfile`、`frontend/Dockerfile`、`backend/docker-compose*.yml`（PR 中 /code-review 用 high，並跑 /security-review）

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | reviewer | 低 | 高 | deploy/ci/check-image-digests.sh:51 | tasks 2.1；supply-chain-security › 第三方映像以 digest 釘選 › 自家映像以變數帶入 | 值以 `${` 開頭一律放行，`image: ${PG_IMAGE:-postgres:16}` 這類「變數＋未釘選預設值」會通過檢查；現有檔案都是 `${…:?…}`，目前無實際漏洞。建議只放行 `${VAR}`／`${VAR:?…}`，有 `:-`／`-` 預設值時檢查預設值，並補測試案例 | PR 備註 |
| 2 | BE | reviewer | 低 | 高 | deploy/ci/check-image-digests.sh:56 | tasks 2.1；supply-chain-security › 第三方映像以 digest 釘選 › 新增未釘選的映像 | 只認行首 `FROM ` 加單一空白；縮排的 `FROM` 或 `FROM` 後接 tab 會被跳過，未釘選基底映像靜默通過；現有 Dockerfile 無此寫法。建議去行首空白後以 `^FROM[ \t]+` 比對，並補測試案例 | PR 備註 |

- **結果**：通過

## 第 2 輪 — PR 中 — 2026-12-07

- **範圍**：origin/main...HEAD（PR 中第 1 輪）
- **已審到**：a7bf9049bc43f663c9d27a9c5adb42324e5274f5（收尾 HEAD）
- **審查指令**：
  - PR 中：CI 全綠（Woodpecker pipeline 57；pipeline 52 因 CI 主機磁碟滿被 kill，user 清理後重跑）；`/code-review high /home/steven/side_projects/littleduck_website/wt/sdp-213-ci-supply-chain origin/main...HEAD`；/security-review 已跑（無漏洞）；reviewer 評定模式（已派）
- **高風險檔案**：`.woodpecker/cd-backend-production.yaml`、`.woodpecker/cd-backend-staging.yaml`、`.woodpecker/cd-frontend-production.yaml`、`.woodpecker/cd-frontend-staging.yaml`、`.woodpecker/ci-backend.yaml`、`.woodpecker/ci-frontend.yaml`、`.woodpecker/scan-backend.yaml`、`.woodpecker/scan-frontend.yaml`、`deploy/ci/check-image-digests.sh`、`deploy/ci/test-check-image-digests.sh`、`deploy/woodpecker/docker-compose.yml`、`backend/Dockerfile`、`frontend/Dockerfile`、`backend/docker-compose.yml`、`backend/docker-compose.prod.yml`、`backend/docker-compose.staging.yml`
- **風險等級**（只有 PR 中）：高 — 命中高風險檔案樣式（CI／CD 與部署）；無破壞性 API 變更；/security-review 無成立發現

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | FE（含 BE 文件、design） | /code-review | 中 | 高 | frontend/.npmrc:2；docs/cicd.md:133；openspec/changes/sdp-213-ci-supply-chain/design.md:113 | supply-chain-security › 前端安裝依賴時不執行套件腳本；tasks 3.1、2.7 | 白名單程序寫「`npm rebuild <套件>`」，但 `ignore-scripts=true` 時 rebuild 也不跑 install script（npm 11.19.1 實測），白名單無效；目前無套件需要白名單。修法：三處改為 `npm rebuild <套件> --ignore-scripts=false` | PR 備註 |
| 2 | BE | /code-review | 中 | 高 | deploy/ci/check-image-digests.sh:12-14 | supply-chain-security › 第三方映像以 digest 釘選 › 新增未釘選的映像；tasks 2.1 | 預設清單只掃固定樣式；新增 `.woodpecker/*.yml`、`docker-compose*.yaml` 或其他位置的 Dockerfile 不會被檢查，未釘選映像可通過 CI；現有檔案全在清單內 | PR 備註 |
| 3 | BE | /code-review | — | — | deploy/ci/check-image-digests.sh:56 | — | 縮排 `FROM` 被跳過 | 不成立：與第 1 輪 #2 重複 |
| 4 | BE | /code-review | — | — | deploy/drone/docker-compose.yml:14 | — | drone 映像未釘選 | 不成立：proposal 明定 deploy/drone/ 不在範圍，交給 SDP-215 |
| 5 | BE | /code-review | 低 | 高 | docs/cicd.md:108；.github/dependabot.yml:3 | design Risks | 同名映像在各檔的 digest 一致性只靠人工程序；Dependabot 不更新 `.woodpecker/`，漏同步時 govulncheck 的 Go 工具鏈會與建置不同 | PR 備註 |
| 6 | BE | /code-review | 低 | 高 | CLAUDE.md:21 | CLAUDE.md「檢查指令」 | 檢查指令表沒列 ci-backend 的 image-digests 步驟（`sh deploy/ci/check-image-digests.sh`） | PR 備註 |
| 7 | FE | /code-review | 低 | 中 | .github/dependabot.yml:24-39、60-64 | supply-chain-security › 依賴自動提出更新 | node major 只在 docker 生態擋，npm 生態的 `@types/node` 會開 major PR | PR 備註 |
| 8 | BE | /code-review | 低 | 高 | deploy/ci/test-check-image-digests.sh:1；.woodpecker/ci-backend.yaml:25 | tasks 2.1；design 變異測試目標 | 檢查腳本的自我測試沒在 CI 或檢查指令表執行，腳本退化成永遠通過時不會被攔下 | PR 備註 |
| 9 | BE | /security-review（附帶說明） | — | — | trivy 指令（ci-*、cd-*-staging、scan-*） | ci-pipeline › 弱點尚無修正版本 | `--ignore-unfixed` 後無修補的 CRITICAL/HIGH 不擋 CI | 不成立：spec 明定只擋已有修正版本的弱點，docs/cicd.md:79 已說明取捨 |

- **結果**：通過
