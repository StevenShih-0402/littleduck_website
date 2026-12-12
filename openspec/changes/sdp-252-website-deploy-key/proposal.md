## Why

SDP-249 把共用主機的部署帳號拆成 `mygo-deploy` 與 `website-deploy`。website 的 CD 改用 `website-deploy` 之前（SDP-251），Woodpecker 要先有這個帳號的私鑰。目前 CD 用的是舊 `deploy` 帳號的私鑰，存在 secret `deploy_ssh_key`。直接覆寫這個 secret 的話，從覆寫到 SDP-251 合併之間 CD 會連不上主機，所以改成新增一個 secret，讓新舊兩把並存（SDP-252）。

## What Changes

- **Woodpecker 新增 secret `website_deploy_ssh_key`**（`[OPS:pre]`，由 service-ops 經 `ldops` 執行）。值是 `website-deploy` 帳號的私鑰，從 repo 外的 `services.env` 以 `stdin_secret` 依名稱送入，私鑰不出現在計畫、輸出與稽核紀錄。事件與 plugin 限定比照 `deploy_ssh_key`：只開 `push`、`deployment`，限定 `appleboy/drone-scp`、`appleboy/drone-ssh`，不開 `pull_request`。完成後以 `ldops secret check` 確認名稱存在。
- **不覆寫、不刪除 `deploy_ssh_key`**。過渡期兩個 secret 並存：`.woodpecker/*` 改用新 secret 與 `username: website-deploy` 屬於 SDP-251；刪除舊 secret 屬於 SDP-253。
- **文件**：`docs/cicd.md` 的 Secret 清單新增 `website_deploy_ssh_key` 一列、說明過渡期並存與接手的 issue、補上建立範例；`docs/deployment-runbook.md` 的部署金鑰步驟與「目前流水線用到的 secret」清單同步更新。
- **合併後確認**（`[OPS:post]`）：合併後 `main` 的 push 觸發的兩條 Staging CD 仍以 `deploy_ssh_key` 部署成功，證明 CD 沒有中斷。
- 非破壞性變更：沒有 API 變更，不改 `backend/`、`frontend/` 的程式碼，不改 `.woodpecker/`。

## Capabilities

### New Capabilities
（無）

### Modified Capabilities
- `ci-server`：新增需求「部署 SSH 金鑰對應單一主機帳號，輪替時先新增再切換」，規定 website 的部署私鑰存成 `website_deploy_ssh_key`、事件與 plugin 的限定，以及換帳號期間新舊 secret 並存、不就地覆寫。

## Impact

- **預計修改的檔案範圍**（判斷能否與其他 issue 並行時用）：
  - `docs/cicd.md`（修改：「Secret 清單」一節的說明段、表格、數量與建立範例）
  - `docs/deployment-runbook.md`（修改：第 0 節之後的「部署金鑰」步驟、「刪除 CI 裡的舊 secret」的 secret 名單）
  - 不改 `backend/`、`frontend/`、`.woodpecker/`、`deploy/`、`ops/`。
  - **與 SDP-251 的檔案重疊**：SDP-251 會改 `.woodpecker/cd-*.yaml`，文件也可能動到 `docs/cicd.md`、`docs/deployment-runbook.md` 的同一段（`username`、ssh 別名）。兩者並行時可能在 docs 有文字衝突，建議本 issue 先合併。
- **外部服務**：Woodpecker repo `StevenShih-0402/littleduck_website` 多一個 secret。PR 的 CI（`ci-backend`、`ci-frontend`，`pull_request` 事件）不使用部署 secret，不受影響。
- **風險**：只動 `docs/`，依 CLAUDE.md 風險分級屬**低**；不命中高風險檔案樣式。維運步驟（新增 secret）屬 L2，要 user 核准。
- **相依**：SDP-249 已完成（`website-deploy` 帳號已建立）。user 已把私鑰放進 `services.env`（多行寫法依 SDP-232）。
- **API**：無變更（`openapi.yaml` 為 `paths: {}`）。
