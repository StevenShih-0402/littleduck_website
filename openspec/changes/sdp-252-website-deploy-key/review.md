# 程式碼審查：sdp-252-website-deploy-key

## 第 1 輪 — PR 前 — 2026-12-12

- **範圍**：origin/main...HEAD
- **已審到**：d05a6b7b887cf1aba5a3be7b602cc57bc17b1d4a
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：無

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | reviewer | 低 | 高 | docs/deployment-runbook.md:90 | Requirement「部署 SSH 金鑰對應單一主機帳號…」 | 第 0 節「風險」段寫 `hetzner_host`、`deploy_ssh_key` 限定 scp／ssh plugin，沒有加上 `website_deploy_ssh_key`，與 docs/cicd.md:271 說法不一致；不影響實際設定 | PR 備註（可留給 SDP-251／SDP-253 一併修正） |
| 2 | BE | reviewer | 低 | 高 | docs/deployment-runbook.md:238 | tasks 1.2 | 「目前流水線用到的 secret」名單含 `website_deploy_ssh_key`，但 `.woodpecker/cd-*.yaml` 在 SDP-251 前尚未引用；改成「需要保留的 secret」較精確 | PR 備註 |

- **結果**：通過

## 第 2 輪 — PR 前 — 2026-12-12

- **範圍**：d05a6b7b887cf1aba5a3be7b602cc57bc17b1d4a..HEAD（CI 退回第 1 次的修正）
- **已審到**：5e9ff7b0a5d9250aed675befb9a5fddb780d4b26
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：`.woodpecker/ci-backend.yaml`、`backend/Dockerfile`

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|

本輪無發現：退回原因（x/net v0.64.0、Go 1.26.12 digest）皆已修正，新 digest 5 處一致、無舊 digest 殘留，go.mod／go.sum 只動 7 個 golang.org/x/* 間接相依。

- **結果**：通過

## 第 1 輪 — PR 中 — 2026-12-12

- **範圍**：origin/main...HEAD
- **已審到**：bf0920984cca55deac2e26fd509b2ffbdc6920d9（收尾 HEAD）
- **審查指令**：
  - PR 中：CI 全綠（pipeline 142：ci/woodpecker/pr/ci-backend、ci/woodpecker/pr/ci-frontend；先前 pipeline 135 的 ci-backend govulncheck 失敗已以 CI 退回第 1 次修正）；`/code-review high /home/steven/side_projects/littleduck_website/wt/sdp-252-website-deploy-key origin/main...HEAD`；/security-review 已跑（無發現）；reviewer 評定模式（已派）
- **高風險檔案**：`.woodpecker/ci-backend.yaml`、`backend/Dockerfile`
- **風險等級**：高 — 命中高風險檔案樣式 `.woodpecker/**`、`**/Dockerfile`（CI 退回修正：Go 1.26.12 映像釘選）；無破壞性 API 變更；/security-review 無成立發現

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | /code-review | 低 | 高 | docs/deployment-runbook.md:80、docs/deployment-runbook.md:85 | tasks 1.1、1.2 | 第 1 節第 8 步「建立 10 個 secret」與第 9 步「repo secret ls 列出 10 個名稱」沒更新；docs/cicd.md 已改為共 11 個（過渡期），Woodpecker 實際也是 11 個。只影響文件，runbook:238 已註明過渡期勿刪 deploy_ssh_key | PR 備註（改為「11 個（過渡期）」或引用 cicd.md；可留給 SDP-253 改回 10 個時一併處理） |

- **結果**：通過
