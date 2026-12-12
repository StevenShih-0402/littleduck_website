# Tasks

本次沒有 `[FE]` 任務，也沒有 `backend/` 的 Go 程式碼變更。第 1 章的 `[BE]` 任務改的是 `docs/`，寫入範圍見 design.md 決策 4：主對話派工前要把主 repo `CLAUDE.md` 的「後端子目錄」暫時放寬為 `backend/、docs/`（或由主對話自己改）。不需要跑 `go test`、`gofmt`；各項的驗證寫在任務內，指令在 worktree 根目錄執行。

## 1. 後端：文件

- [x] 1.1 [BE] 更新 `docs/cicd.md` 的「Secret 清單」一節（已完成，驗證通過）：
  - 說明段：「`hetzner_host`、`deploy_ssh_key` 另限定在 … 兩個 plugin」加上 `website_deploy_ssh_key`。
  - 表格：在 `deploy_ssh_key` 下一列新增 `website_deploy_ssh_key`：用途「`website-deploy` 帳號的私鑰（SDP-249 拆分的 website 部署帳號）」、值「user 產生的私鑰內容，放在 repo 外的 `services.env`，由 service-ops 以 `stdin_secret` 寫入」、事件 `push、deployment`、限定映像 `appleboy/drone-scp`、`appleboy/drone-ssh`。`deploy_ssh_key` 那列的用途補註「過渡期保留，SDP-251 改用新 secret 後由 SDP-253 刪除」。
  - 表格下加一段「過渡期（SDP-252）」：兩個 secret 並存；流水線目前仍引用 `deploy_ssh_key`；SDP-251 把 `.woodpecker/cd-*.yaml` 改為 `from_secret: website_deploy_ssh_key`、`username: website-deploy`；SDP-253 刪除 `deploy_ssh_key`。輪替部署金鑰時先新增、切換、部署成功後才刪舊的，不就地覆寫。
  - 「共 10 個」改成「共 11 個（過渡期；SDP-253 後回到 10 個）」。
  - 建立範例：新增一行 `woodpecker-cli repo secret add --repository $R --name website_deploy_ssh_key --value @<私鑰檔> --event push --event deployment --image appleboy/drone-scp --image appleboy/drone-ssh`（私鑰檔路徑以佔位寫，不寫實際路徑），並註明經 `/ops` 由 Pokota 執行時改用 `stdin_secret`，見 `docs/ops-agents.md`。

  驗證：`grep -c 'website_deploy_ssh_key' docs/cicd.md` 至少 `4`（說明段、表格、過渡期段、範例）；`grep -n '共 11 個' docs/cicd.md` 有輸出；`grep -nE 'BEGIN [A-Z ]*PRIVATE KEY' docs/cicd.md` 沒有輸出。
- [x] 1.2 [BE] 更新 `docs/deployment-runbook.md`（已完成，驗證通過）：
  - 第 2 步「部署金鑰」之後加註：SDP-249 起 website 改用 `website-deploy` 帳號，私鑰存成 `website_deploy_ssh_key`（事件與 plugin 限定同 `deploy_ssh_key`），過渡期兩者並存，切換與刪除由 SDP-251、SDP-253 接手；並附上新增前在本機確認私鑰能登入的指令 `ssh -i <私鑰檔> -o IdentitiesOnly=yes website-deploy@<主機> 'echo ok'`（預期印出 `ok`）。
  - 「刪除 CI 裡的舊 secret」一步的「目前流水線用到的 secret 只有這 10 個」名單：加上 `website_deploy_ssh_key`，並註明過渡期兩把部署金鑰並存、`deploy_ssh_key` 等 SDP-253 再刪，不要在這一步刪除。

  驗證：`grep -n 'website_deploy_ssh_key' docs/deployment-runbook.md` 命中第 2 步附近與舊 secret 名單兩處；`grep -n 'website-deploy@<主機>' docs/deployment-runbook.md` 有輸出；`grep -nE 'BEGIN [A-Z ]*PRIVATE KEY' docs/deployment-runbook.md` 沒有輸出。

## 2. 維運

- [x] 2.1 [OPS:pre][service-ops] woodpecker：新增 repo secret `website_deploy_ssh_key`，值是 `website-deploy` 帳號的私鑰，以 `stdin_secret` 依 `services.env` 裡的名稱引用（`--value @/dev/stdin`）；事件只開 `push`、`deployment`，限定映像 `appleboy/drone-scp`、`appleboy/drone-ssh`，不開 `pull_request`。**不覆寫、不刪除 `deploy_ssh_key`**。計畫要有 `verify`（`woodpecker-cli repo secret ls`，確認名稱、事件、映像）與 `rollback`（`repo secret rm --name website_deploy_ssh_key`）。執行後以 `ldops secret check woodpecker` 確認名稱存在，且 `deploy_ssh_key` 仍在。私鑰不得出現在計畫、輸出與稽核紀錄。`services.env` 找不到對應名稱時停下回報，不產生含字面值的步驟。 — 已執行，plan p-20261212-142447-7dda
- [ ] 2.2 [OPS:post][service-ops] woodpecker：確認合併後 `main` 的 push 觸發的 `cd-backend-staging`、`cd-frontend-staging` 兩條 pipeline 都成功（仍使用 `deploy_ssh_key`，證明過渡期 CD 沒有中斷），並再跑一次 `ldops secret check woodpecker`，確認 `website_deploy_ssh_key`、`deploy_ssh_key` 都在。只讀，不改任何設定；任一條失敗就停下回報。

## Workflow follow-up

- SDP-251：`.woodpecker/cd-*.yaml` 改用 `from_secret: website_deploy_ssh_key` 與 `username: website-deploy`，合併後觸發前後端 Staging 與 Production 部署確認。
- SDP-253：SDP-251 部署成功後，刪除 Woodpecker 的 `deploy_ssh_key` 與主機的 `deploy` 帳號，並把文件的過渡期說明拿掉、secret 數量改回 10 個。
