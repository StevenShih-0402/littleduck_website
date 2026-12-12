## Why

SDP-249 把共用主機的部署帳號拆成 `mygo-deploy` 與 `website-deploy`，SDP-252 已在 Woodpecker 新增 `website-deploy` 的私鑰 `website_deploy_ssh_key`（PR #51 已合併）。但 littleduck_website 的 CD 仍以舊的 `deploy` 帳號、舊 secret `deploy_ssh_key` 部署，`ops/host-ops.toml` 也還在用舊的 ssh 別名 `littleduck-hetzner`。不切換的話，SDP-253 刪不掉舊 `deploy` 帳號。另外，Woodpecker server／agent 的容器沒有 log 輪替設定（SDP-249 第 5 步移過來），log 會無限成長。

## What Changes

- **CD 改用 `website-deploy` 帳號**：`.woodpecker/cd-backend-staging.yaml`、`cd-backend-production.yaml`、`cd-frontend-staging.yaml`、`cd-frontend-production.yaml` 的 `upload`（`appleboy/drone-scp`）與 `deploy`（`appleboy/drone-ssh`）兩個步驟：
  - `username: deploy` → `username: website-deploy`；
  - `from_secret: deploy_ssh_key` → `from_secret: website_deploy_ssh_key`（issue 原文只寫改 `username`；SDP-252 的做法是新增 secret 而不是覆寫，所以 secret 名稱也要一起換，見 design.md 決策 1）；
  - 檔頭註解提到 `deploy_ssh_key` 的地方一併更新。
  - `appleboy/drone-scp`、`drone-ssh` 是 plugin 映像名稱，不改。
- **ssh 別名改名**：`ops/host-ops.toml` 四筆主機的 `ssh = "littleduck-hetzner"` → `ssh = "littleduck-host-website"`。`ops/host-ops.example.toml` 是通用範例（別名寫 `prod-app`），本來就沒有 `littleduck-hetzner`，不需要改（與 issue 原文的差異）。
- **Woodpecker log 輪替**：`deploy/woodpecker/docker-compose.yml` 的 `woodpecker-server`、`woodpecker-agent` 加上 `logging:`，`json-file`、`max-size: "10m"`、`max-file: "3"`，寫法與 `backend/docker-compose.prod.yml`、`deploy/web/docker-compose.prod.yml` 的 `x-logging` 錨點一致（SDP-211）。
- **文件**（user 決定全面改）：
  - `docs/cicd.md`、`docs/deployment-runbook.md` 描述「CD 用哪個帳號、哪個 secret」的段落改成目前狀態：流水線已改用 `website_deploy_ssh_key` 與 `website-deploy`；`deploy_ssh_key` 不再被引用，保留到 SDP-253 刪除。Woodpecker 一節補上 log 輪替設定與套用方式。
  - 文件中其他仍寫 `deploy` 帳號的地方一併改成 `website-deploy`：
    - runbook 的前置條件、初次建置的 `chown deploy:`、部署金鑰步驟、GHCR、第 6 節回滾的 `ssh deploy@`、Staging 帳密檔說明；
    - `docs/db-backup-runbook.md`、`docs/disk-maintenance-runbook.md` 的手動指令與 crontab 說明；
    - `deploy/backup/db-backup.sh`、`deploy/maintenance/journald-littleduck.conf` 的註解。
  - 主機現況在 SDP-253 前不會變的兩件事（`deploy_ssh_key` 仍在、crontab 仍在 `deploy` 底下）加上過渡註記。
- **維運**（`[OPS]`）：合併前由 user 手動完成本機 ssh 別名、以 root 校正檔案擁有者，並確認 `website-deploy` 具備 CD 所需權限；合併後確認前後端 Staging／Production 都以 `website-deploy` 部署成功、套用 Woodpecker 的 compose 並以 `docker inspect` 確認 log 設定。
- 非破壞性變更：沒有 API 變更，不改 `backend/`、`frontend/` 的程式碼。

## Capabilities

### New Capabilities
（無）

### Modified Capabilities
- `ci-server`：
  - 修改需求「部署 SSH 金鑰對應單一主機帳號，輪替時先新增再切換」：CD 的 scp／ssh 步驟 MUST 以 `website-deploy` 登入並引用 `website_deploy_ssh_key`，MUST NOT 再引用 `deploy_ssh_key` 或以 `deploy` 登入；移除「過渡期仍引用舊 secret」的情境。
  - 新增需求「CI server 容器輪替 log」：server 與 agent 使用 `json-file`、`10m` × `3`。
- `edge-sites`：修改需求「安裝站台前在 Nginx 容器內檢查憑證」，執行帳號從 `deploy` 改成 `website-deploy`（行為不變）。
- `host-disk-maintenance`：修改需求「每週自動清理超過保留時間的 build cache」，排程帳號改成 `website-deploy`，並註明 SDP-253 搬移前仍在 `deploy`。

## Impact

- **預計修改的檔案範圍**（判斷能否與其他 issue 並行時用）：
  - `.woodpecker/cd-backend-staging.yaml`、`.woodpecker/cd-backend-production.yaml`、`.woodpecker/cd-frontend-staging.yaml`、`.woodpecker/cd-frontend-production.yaml`（修改：`upload`、`deploy` 步驟的 `username`、`key.from_secret`，檔頭註解）
  - `ops/host-ops.toml`（修改：四筆 `ssh`）
  - `deploy/woodpecker/docker-compose.yml`（修改：新增 `x-logging` 錨點與兩個服務的 `logging:`）
  - `docs/cicd.md`（修改：「Secret 清單」說明段、`deploy_ssh_key` 一列、「過渡期」段、`install-sites.sh` 說明中的帳號）
  - `docs/deployment-runbook.md`（修改：第 0 節前置條件表；第 1 節第 4、5 步、「風險」段與新增 log 說明；第 2 節第 1、2、3、5 步；第 3 節第 1 步；第 6 節回滾；第 7 節帳密檔說明；「刪除 CI 裡的舊 secret」名單）
  - `docs/db-backup-runbook.md`、`docs/disk-maintenance-runbook.md`（修改：`ssh deploy@`、crontab 與 sudo 說明的帳號）
  - `deploy/backup/db-backup.sh`、`deploy/maintenance/journald-littleduck.conf`（只改註解）
  - 不改 `backend/`、`frontend/`、`ops/host-ops.example.toml`、`docs/ops-agents.md`、`openspec/changes/archive/**`、`openspec/changes/sdp-215-security-cleanup/**`。
  - 與其他進行中的 issue：`openspec/changes/sdp-215-security-cleanup/` 的 tasks 引用 `littleduck-hetzner` 與 `deploy` 帳號，user 決定不動。
- **風險分級**：命中高風險檔案樣式 `.woodpecker/**`、`deploy/**`，依 CLAUDE.md 判定為**高**，PR 中要跑 `/security-review`，合併前停下等 user 回覆「合併」。
- **合併即生效**：合併後 push 到 `main` 立刻觸發兩條 Staging CD，會以 `website-deploy` 登入。所以主機端前置（檔案擁有者、`/opt/edge-sites` 寫入權限、docker 與 GHCR 讀取）必須在合併前完成，列為 `[OPS:pre]` 手動任務。
- **外部服務**：Woodpecker secret 不變（`website_deploy_ssh_key` 已由 SDP-252 建立）。
- **相依**：SDP-249（帳號已建立）、SDP-252（secret 已建立）都已完成。本單部署成功後 SDP-253 才能刪除 `deploy_ssh_key` 與 `deploy` 帳號。
- **API**：無變更（`openapi.yaml` 為 `paths: {}`）。
