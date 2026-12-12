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
