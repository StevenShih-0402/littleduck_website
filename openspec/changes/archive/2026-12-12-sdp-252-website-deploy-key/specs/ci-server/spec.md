## ADDED Requirements

### Requirement: 部署 SSH 金鑰對應單一主機帳號，輪替時先新增再切換
littleduck_website 的 CD 連主機用的 SSH 私鑰 SHALL 存在 Woodpecker repo secret `website_deploy_ssh_key`，內容是主機 `website-deploy` 帳號的私鑰。這個 secret MUST 只開放 `push` 與 `deployment` 事件、MUST NOT 開放 `pull_request`，且 MUST 限定只給 `appleboy/drone-scp`、`appleboy/drone-ssh` 兩個 plugin 映像使用。私鑰 MUST NOT 出現在 repo、維運計畫、指令輸出或稽核紀錄的明文中。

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
- **WHEN** `website_deploy_ssh_key` 已新增，但流水線仍引用舊的 `deploy_ssh_key`
- **THEN** 推送到 `main` 觸發的 Staging CD 照常以舊 secret 部署成功
