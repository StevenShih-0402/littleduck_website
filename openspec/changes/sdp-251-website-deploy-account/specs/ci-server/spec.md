## MODIFIED Requirements

### Requirement: 部署 SSH 金鑰對應單一主機帳號，輪替時先新增再切換
littleduck_website 的 CD 連主機用的 SSH 私鑰 SHALL 存在 Woodpecker repo secret `website_deploy_ssh_key`，內容是主機 `website-deploy` 帳號的私鑰。這個 secret MUST 只開放 `push` 與 `deployment` 事件、MUST NOT 開放 `pull_request`，且 MUST 限定只給 `appleboy/drone-scp`、`appleboy/drone-ssh` 兩個 plugin 映像使用。私鑰 MUST NOT 出現在 repo、維運計畫、指令輸出或稽核紀錄的明文中。

CD（後端與前端的 Staging、Production）上傳部署包與遠端部署的步驟 SHALL 以 `website-deploy` 帳號登入主機，並以 `from_secret: website_deploy_ssh_key` 取得私鑰；流水線 MUST NOT 再以 `deploy` 帳號登入，也 MUST NOT 再引用 `deploy_ssh_key`。

更換部署帳號或金鑰時 SHALL 先以新名稱新增 secret，等流水線改用新 secret 並部署成功後才刪除舊 secret；MUST NOT 就地覆寫流水線正在使用的 secret。過渡期間新舊兩個 secret 可以並存。

#### Scenario: 新 secret 已建立
- **WHEN** 管理員以 `woodpecker-cli repo secret ls` 列出本 repo 的 secret
- **THEN** 清單中有 `website_deploy_ssh_key`，事件為 `push`、`deployment`，限定映像為 `appleboy/drone-scp`、`appleboy/drone-ssh`

#### Scenario: PR 建置拿不到新金鑰
- **WHEN** 由 PR 觸發的 CI workflow 執行
- **THEN** 該 workflow 取不到 `website_deploy_ssh_key`

#### Scenario: 一般步驟讀不到新金鑰
- **WHEN** 流水線中不是 `appleboy/drone-scp`、`appleboy/drone-ssh` 映像的步驟以 `from_secret: website_deploy_ssh_key` 引用
- **THEN** Woodpecker 不把該 secret 提供給這個步驟

#### Scenario: 過渡期 CD 不中斷
- **WHEN** `website_deploy_ssh_key` 已新增，但流水線仍引用舊的 `deploy_ssh_key`（切換前的過渡期）
- **THEN** 推送到 `main` 觸發的 Staging CD 照常以舊 secret 部署成功

#### Scenario: 流水線只引用新帳號與新 secret
- **WHEN** 在 repo 根目錄執行 `git grep -nE 'username: deploy$|from_secret: deploy_ssh_key' -- .woodpecker/`
- **THEN** 沒有任何輸出；且四份 `cd-*.yaml` 的 scp 與 ssh 步驟都是 `username: website-deploy`、`from_secret: website_deploy_ssh_key`

#### Scenario: 以新帳號部署 Staging 成功
- **WHEN** 切換後有 commit 推送到 `main`
- **THEN** `cd-backend-staging`、`cd-frontend-staging` 的 `upload`、`deploy`、`smoke` 步驟都成功，部署目錄中本次上傳的檔案擁有者為 `website-deploy`

#### Scenario: 以新帳號部署 Production 成功
- **WHEN** 管理員對切換後的 push pipeline 按 Deploy、Target 填 `production`
- **THEN** `cd-backend-production`、`cd-frontend-production` 都成功，Production 的健康檢查通過

#### Scenario: 舊 secret 不再被使用
- **WHEN** 流水線改用 `website_deploy_ssh_key` 且 Staging 與 Production 都部署成功後
- **THEN** `deploy_ssh_key` 可以刪除而不影響任何 CD（刪除由後續 issue 執行）

## ADDED Requirements

### Requirement: CI server 容器輪替 log
Woodpecker server 與 agent 的容器 SHALL 使用 `json-file` log driver，單檔上限 `10m`、最多保留 `3` 個檔案，與網站前後端容器的 log 設定一致。這個設定 MUST 寫在 repo 的 Woodpecker compose 檔，主機上的 compose 檔以 repo 版本為準，不只在主機上手動修改。

#### Scenario: log 設定生效
- **WHEN** 在主機上執行 `docker inspect --format '{{.HostConfig.LogConfig.Type}} {{.HostConfig.LogConfig.Config}}' littleduck-woodpecker-server littleduck-woodpecker-agent`
- **THEN** 兩行都是 `json-file`，且 Config 含 `max-file:3` 與 `max-size:10m`

#### Scenario: compose 檔含 log 設定
- **WHEN** 檢視 `deploy/woodpecker/docker-compose.yml`
- **THEN** `woodpecker-server` 與 `woodpecker-agent` 兩個服務都有 `logging`，driver 為 `json-file`，options 為 `max-size: "10m"`、`max-file: "3"`
