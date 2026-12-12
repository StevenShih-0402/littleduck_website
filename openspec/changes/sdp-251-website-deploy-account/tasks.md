# Tasks

本次沒有 `[FE]` 任務，也沒有 `backend/` 的 Go 程式碼變更。驗證中的 `grep -P` 需要 GNU grep。第 1、2 章的 `[BE]` 任務改的是 `.woodpecker/`、`ops/`、`deploy/`、`docs/`，寫入範圍見 design.md 決策 6（主對話已把主 repo `CLAUDE.md` 的「後端子目錄」暫時放寬為 `backend/、deploy/、docs/、.woodpecker/、ops/`）。不需要跑 `go test`、`gofmt`；各項的驗證寫在任務內，指令在 worktree 根目錄執行。第 1 章各項互不相依，可以任意順序做；第 2 章依第 1 章的結果寫文件。

## 1. 後端：設定檔

- [x] 1.1 [BE] 四份 CD 改用 `website-deploy`（已完成：8 處 username 與 secret 已換、lint 通過）：`.woodpecker/cd-backend-staging.yaml`、`cd-backend-production.yaml`、`cd-frontend-staging.yaml`、`cd-frontend-production.yaml` 的 `upload`（`appleboy/drone-scp`）與 `deploy`（`appleboy/drone-ssh`）步驟：
  - `username: deploy` → `username: website-deploy`（共 8 處）；
  - `key: from_secret: deploy_ssh_key` → `from_secret: website_deploy_ssh_key`（共 8 處）；
  - 檔頭註解「`hetzner_host、deploy_ssh_key` 另限定 scp／ssh plugin」改成 `website_deploy_ssh_key`（有這行的檔案都改）。
  - 不改映像名稱、`host`、`target`、`script` 等其他設定。

  驗證：`git grep -nE 'username: deploy$|deploy_ssh_key' -- .woodpecker/ | grep -v website_deploy_ssh_key` 沒有輸出；`git grep -c 'username: website-deploy' -- .woodpecker/` 四份各 `2`；`git grep -c 'from_secret: website_deploy_ssh_key' -- .woodpecker/` 四份各 `2`；`docker run --rm -v "$PWD:$PWD" -w "$PWD" woodpeckerci/woodpecker-cli:v3.20.1 lint .woodpecker/` 沒有錯誤；`git diff --stat -- .woodpecker/` 只有這四份檔案。
- [x] 1.2 [BE] `ops/host-ops.toml` 四筆主機（`api-production`、`api-staging`、`web-production`、`web-staging`）的 `ssh = "littleduck-hetzner"` 改成 `ssh = "littleduck-host-website"`；檔頭註解「共用同一個 ssh 別名」後可補一句「別名以 `website-deploy` 登入（SDP-251）」。其他欄位不動。`ops/host-ops.example.toml` 不改。

  驗證：`git grep -n littleduck-hetzner -- ':!openspec/changes/archive' ':!openspec/changes/sdp-215-security-cleanup'` 沒有輸出；`grep -c 'ssh = "littleduck-host-website"' ops/host-ops.toml` 為 `4`；`python3 -c 'import tomllib;d=tomllib.load(open("ops/host-ops.toml","rb"));assert {h["ssh"] for h in d["hosts"].values()}=={"littleduck-host-website"}'` 成功。
- [x] 1.3 [BE] `deploy/woodpecker/docker-compose.yml` 加上 log 輪替：在 `name:` 之後新增與 `backend/docker-compose.prod.yml` 相同的錨點 `x-logging: &default-logging`（`driver: json-file`、`options: max-size: "10m"`、`max-file: "3"`），`woodpecker-server`、`woodpecker-agent` 各加 `logging: *default-logging`；檔頭註解補一行說明 log 輪替與 SDP-211 一致、修改後要手動套用到 `/opt/woodpecker`（見 runbook 第 1 節）。

  驗證：`python3 -c 'import yaml;d=yaml.safe_load(open("deploy/woodpecker/docker-compose.yml"));exp={"driver":"json-file","options":{"max-size":"10m","max-file":"3"}};assert all(d["services"][s]["logging"]==exp for s in ("woodpecker-server","woodpecker-agent"))'` 成功；`git diff -- deploy/woodpecker/docker-compose.yml` 除了 log 設定與註解沒有其他變動。

## 2. 後端：文件

- [x] 2.1 [BE] 更新 `docs/cicd.md` 的「Secret 清單」一節：
  - `deploy_ssh_key` 一列的用途改成「`deploy` 帳號的 `ci_deploy` 私鑰（SDP-251 起流水線不再引用，保留到 SDP-253 刪除）」。
  - 「**過渡期（SDP-252）**」段改寫為目前狀態：SDP-251 起 `.woodpecker/cd-*.yaml` 的 scp／ssh 步驟以 `username: website-deploy`、`from_secret: website_deploy_ssh_key` 連線；`deploy_ssh_key` 不再被引用，SDP-253 刪除；保留「輪替部署金鑰時先新增、切換、部署成功後才刪舊的，不就地覆寫」這句。
  - 「共 11 個（過渡期；SDP-253 後回到 10 個）」維持不變。
  - 「Nginx 站台」一節 `install-sites.sh` 的說明：「所以 `deploy` 不需要讀主機 `/etc/letsencrypt/live`」改成 `website-deploy`。

  驗證：`grep -n '流水線目前仍引用' docs/cicd.md` 沒有輸出；`grep -n 'username: website-deploy' docs/cicd.md` 有輸出；`grep -n 'website-deploy. 不需要讀' docs/cicd.md` 有輸出；`grep -nE 'BEGIN [A-Z ]*PRIVATE KEY' docs/cicd.md` 沒有輸出。
- [x] 2.2 [BE] 更新 `docs/deployment-runbook.md`：
  - 第 1 節「**風險**」段：「`hetzner_host`、`deploy_ssh_key` 限定在 scp／ssh plugin」改成 `hetzner_host`、`website_deploy_ssh_key`（SDP-252 review 的 PR 備註）。
  - 第 1 節第 9 步「驗證」之後或「版本」之前，新增一段「**log**」：server 與 agent 使用 `json-file`、`10m` × `3`（SDP-251，與 SDP-211 一致）；修改 `deploy/woodpecker/docker-compose.yml` 後要把檔案複製到 `/opt/woodpecker` 再 `docker compose up -d`，重建 agent 會中斷執行中的 pipeline，要在沒有 pipeline 執行時做；以 `docker inspect --format '{{.HostConfig.LogConfig.Type}} {{.HostConfig.LogConfig.Config}}' littleduck-woodpecker-server littleduck-woodpecker-agent` 確認。
  - 第 0 節前置條件表：「主機」一列的「`deploy` 帳號（只能操作 docker、無 sudo）」改成 website 專用的 `website-deploy` 帳號（SDP-249 拆分，在 `docker` 群組、無 sudo）；「mygo 的 Nginx 要唯讀掛載秘密目錄」一列的「`/opt/edge-sites` 是 `deploy` 可寫」改成 `website-deploy`。
  - 第 1 節第 4 步：`sudo chown deploy: /opt/woodpecker` → `sudo chown website-deploy: /opt/woodpecker`；註解「以 deploy 身分」→「以 website-deploy 身分」。
  - 第 1 節第 5 步：`scp -i ~/.ssh/hetzner_prod_deploy … deploy@<主機>:/tmp/`、`ssh -i ~/.ssh/hetzner_prod_deploy deploy@<主機> …` 改成以 `website-deploy@<主機>` 連線（`-i` 改成 `<website-deploy 私鑰>` 佔位，不沿用 mygo 的金鑰）；下一段「`deploy` 不需要讀 `/etc/letsencrypt`」改成 `website-deploy`。
  - 第 2 節第 1 步與第 3 節第 1 步：`sudo chown deploy: /opt/littleduck-api*`、`sudo chown deploy: /opt/littleduck-web*` → `website-deploy:`。
  - 第 2 節第 2 步「部署金鑰」改寫成 `website-deploy` 版本：公鑰加到 `/home/website-deploy/.ssh/authorized_keys`；私鑰存成 `website_deploy_ssh_key`（範例指令的 `--name` 與 `--value @<私鑰檔>` 同步改）；本機登入測試改成 `website-deploy@<主機>`。原本 `ci_deploy`／`deploy_ssh_key`／`deploy@<主機>` 的內容收成一句：舊 `deploy` 帳號的 `deploy_ssh_key` 自 SDP-251 起不再被流水線引用，保留到 SDP-253 刪除。
  - 第 2 節第 3 步「GHCR 讀取權限」：改成 `website-deploy` 要執行過 `docker login ghcr.io`（package 為 private 時，PAT 只需 `read:packages`），SDP-251 合併前以維運任務 3.3 實際 `docker pull` 確認。
  - 第 2 節第 5 步「確認目錄擁有者」：「CD 以 `deploy` 身分寫入」改成 `website-deploy`；`ls -ld` 的註解「擁有者都要是 deploy」→ `website-deploy`；`chown -R deploy: …` → `chown -R website-deploy: …`；`.env` 註解「只給 deploy 讀」→ `website-deploy`。
  - 第 6 節回滾：「`deploy` 帳號的 `docker login ghcr.io` 也要有效」→ `website-deploy`；後端與前端的 `ssh deploy@<主機>` → `ssh website-deploy@<主機>`。
  - 第 7 節：「`deploy` 不能寫入」（`/opt/mygo-v2-auth`）、「與 `deploy` 可寫的站台設定同目錄」改成 `website-deploy`。
  - 「刪除 CI 裡的舊 secret」一步：把「目前流水線用到的 secret 只有這些」改成「需要保留的 secret 只有這些」（SDP-252 review 的 PR 備註），名單不變；「過渡期兩把部署金鑰並存」一句改成「`deploy_ssh_key` 流水線已不再引用，但等 SDP-253 再刪」。

  驗證：`grep -n "hetzner_host\`、\`website_deploy_ssh_key\` 限定" docs/deployment-runbook.md` 有輸出；`grep -n 'LogConfig' docs/deployment-runbook.md` 有輸出；`grep -n '需要保留的 secret' docs/deployment-runbook.md` 有輸出；`grep -n '/home/website-deploy/.ssh/authorized_keys' docs/deployment-runbook.md` 有輸出；`grep -nE 'deploy@|chown (-R )?deploy:|/home/deploy/|hetzner_prod_deploy' docs/deployment-runbook.md | grep -v 'website-deploy@'` 沒有輸出；`grep -nP '(?<![\w-])deploy\x60?\s?(帳號|身分|不|可寫|沒有|被|讀)' docs/deployment-runbook.md | grep -v SDP-253` 沒有輸出；`grep -nE 'BEGIN [A-Z ]*PRIVATE KEY' docs/deployment-runbook.md` 沒有輸出。
- [x] 2.3 [BE] 其餘文件與註解改成 `website-deploy`：
  - `docs/db-backup-runbook.md`：所有 `ssh deploy@<主機>`（建備份目錄、手動備份、還原、還原演練，共 7 處）→ `ssh website-deploy@<主機>`；「`deploy` 帳號的 crontab」→「`website-deploy` 帳號的 crontab（SDP-253 搬移前仍在 `deploy` 帳號底下）」；排錯表「`deploy` 被 `/etc/cron.deny` 擋下」→ `website-deploy`。
  - `docs/disk-maintenance-runbook.md`：「`deploy` 帳號的 crontab 每週執行」改法同上（附 SDP-253 搬移前的註記）；「`deploy` 沒有 sudo」→ `website-deploy`。
  - `deploy/backup/db-backup.sh` 第 8 行註解「由 deploy 帳號的 crontab 呼叫」→「由 website-deploy 帳號的 crontab 呼叫（SDP-253 搬移前仍在 deploy）」；`deploy/maintenance/journald-littleduck.conf` 第 3 行註解「deploy 帳號做不到」→「website-deploy 帳號做不到」。只改註解，不動程式。
  - 不改 `docs/ops-agents.md`（ops kit 的通用說明，`User deploy` 在 `prod-app` 範例裡，第 274 行是通用建議）。

  驗證：`grep -nE 'deploy@' docs/db-backup-runbook.md docs/disk-maintenance-runbook.md | grep -v 'website-deploy@'` 沒有輸出；`grep -nP '(?<![\w-])deploy\x60?\s?(帳號|身分|不|可寫|沒有|被|讀)' docs/db-backup-runbook.md docs/disk-maintenance-runbook.md deploy/backup/db-backup.sh deploy/maintenance/journald-littleduck.conf | grep -v SDP-253` 沒有輸出；`sh -n deploy/backup/db-backup.sh` 成功；`git diff -U0 -- deploy/backup/db-backup.sh deploy/maintenance/journald-littleduck.conf | grep '^[-+][^-+]' | grep -v '^[-+]#'` 沒有輸出（只改註解）。
- [x] 2.4 [BE] 完成條件總檢查（不改檔）：
  - `git grep -nE 'username: deploy$|littleduck-hetzner' -- ':!openspec/changes/archive' ':!openspec/changes/sdp-215-security-cleanup'` 沒有輸出；
  - `grep -rnE 'deploy@|chown (-R )?deploy:|/home/deploy/' docs deploy | grep -v 'website-deploy@'` 沒有輸出；
  - `grep -rnP '(?<![\w-])deploy\x60?\s?(帳號|身分|不|可寫|沒有|被|讀)' docs deploy --exclude=ops-agents.md | grep -v SDP-253` 沒有輸出（剩下的 `deploy` 帳號字樣都是 `deploy_ssh_key`、crontab 搬移等過渡期說明，都標了 SDP-253）；
  - `git diff --name-only origin/main` 只有 1.1–2.3 列出的檔案與本變更目錄。

## 3. 維運

主機端前置要在**合併前**完成：合併到 `main` 會立刻以 `website-deploy` 觸發 Staging CD。3.1–3.3 需要 root、user 的私鑰或新別名（合併前主 repo 的 `ops/host-ops.toml` 還是舊別名），依 user 決定一律手動，指令在 user 本機、repo 根目錄執行；`<主機 IP>`、`<私鑰檔>`、`<root 登入方式>`、`<腳本路徑>` 由 user 代入。

- [ ] 3.1 [OPS:pre][host-ops] 本機：`~/.ssh/config` 新增別名 `littleduck-host-website`，以 `website-deploy` 與它自己的金鑰登入（mygo 用另一個別名 `littleduck-host-mygo`，不共用）；確認能免密碼連上且登入帳號是 `website-deploy`（預期印出 `website-deploy`）。合併後 `ldops host-ops` 靠這個別名連線，沒有別名會被鎖在外面。 — 手動：`printf '\nHost littleduck-host-website\n  HostName <主機 IP>\n  User website-deploy\n  IdentityFile <私鑰檔>\n  IdentitiesOnly yes\n' >> ~/.ssh/config && ssh -o BatchMode=yes littleduck-host-website 'id -un'`
- [ ] 3.2 [OPS:pre][host-ops] 主機（root）：重跑 mygo_v2_anon 的 `ops/host-scripts/create-deploy-accounts.sh --apply`，把 `deploy` 留下、`website-deploy` 群組不能寫的檔案擁有者校正為 `website-deploy`（SDP-249 決策 3；SDP-251 comment 列出 `/opt/littleduck-api-staging` 的 7 個檔案，production 與前端目錄同樣處理）。 — 手動：`ssh <root 登入方式> 'sh <腳本路徑>/create-deploy-accounts.sh --apply'`
- [ ] 3.3 [OPS:pre][host-ops] 主機（`website-deploy`）：確認 CD 會做的事 `website-deploy` 都做得到——四個部署目錄最上層沒有 `website-deploy` 改寫不了的檔案（CD 上傳的部署包會覆寫這一層；`.env`、`*.env` 不由 CD 寫入，排除）、可寫部署目錄與 `/opt/edge-sites`、`/opt/woodpecker/docker-compose.yml`、能用 docker、能從 GHCR 拉映像（預期最後印出 `ok`，`find` 沒有輸出）。任一項失敗就停下，不要合併：GHCR 拉取失敗（user 不確定 package 是否 public）時，需由 user 替 `website-deploy` 執行 `docker login ghcr.io`（PAT 只需 `read:packages`）後重跑本項；目錄不可寫時由 user 以 root 處理（user 已確認帳號腳本涵蓋 `/opt/edge-sites` 與 `/opt/woodpecker`，本項仍照樣檢查）。 — 手動：`ssh littleduck-host-website 'find /opt/littleduck-api /opt/littleduck-api-staging /opt/littleduck-web /opt/littleduck-web-staging -maxdepth 1 -type f ! -name "*.env" ! -name .env ! -writable; for d in /opt/littleduck-api /opt/littleduck-api-staging /opt/littleduck-web /opt/littleduck-web-staging /opt/edge-sites /opt/woodpecker/docker-compose.yml; do test -w "$d" || { echo "不可寫：$d"; exit 1; }; done && docker ps -q >/dev/null && docker pull -q ghcr.io/stevenshih-0402/littleduck-api:latest >/dev/null && docker pull -q ghcr.io/stevenshih-0402/littleduck-web:latest >/dev/null && echo ok'`
- [ ] 3.4 [OPS:post][service-ops] woodpecker：確認合併 commit 的 push 觸發的 `cd-backend-staging`、`cd-frontend-staging` 兩條 pipeline 都成功（`upload`、`deploy`、`smoke` 皆通過，代表已以 `website-deploy` 部署）。只讀；任一條失敗就停下回報，失敗步驟的 log 摘要（不含秘密）一併回報。
- [ ] 3.5 [OPS:post][host-ops] api-staging、web-staging：以新別名 `littleduck-host-website` 跑健康檢查（`ops/host-ops.toml` 的 health），並以 L0 讀取 `ls -la <app_dir>` 確認本次上傳的 `image.txt`、`remote-deploy.sh` 擁有者為 `website-deploy`。連不上時停下，先確認 3.1 的別名。
- [ ] 3.6 [OPS:post][host-ops] Woodpecker（`/opt/woodpecker`）：在 3.4 兩條 Staging 都結束、沒有 pipeline 執行時，把合併後的 `deploy/woodpecker/docker-compose.yml` 放到主機並重建 server 與 agent，以 `docker inspect` 確認兩個容器都是 `json-file` 且 Config 含 `max-file:3`、`max-size:10m`，再確認 `https://ci.stevenshih-littleduck.com/` 回 `200`。`ops/host-ops.toml` 沒有指向 `/opt/woodpecker` 的主機，所以手動（見 design.md 決策 4）。 — 手動：`git pull --ff-only && scp deploy/woodpecker/docker-compose.yml littleduck-host-website:/opt/woodpecker/docker-compose.yml && ssh littleduck-host-website 'cd /opt/woodpecker && docker compose up -d && docker inspect --format "{{.Name}} {{.HostConfig.LogConfig.Type}} {{.HostConfig.LogConfig.Config}}" littleduck-woodpecker-server littleduck-woodpecker-agent' && curl -sS -o /dev/null -w '%{http_code}\n' https://ci.stevenshih-littleduck.com/`
- [ ] 3.7 [OPS:post][service-ops] woodpecker：user 依 `docs/cicd.md` 對合併 commit 的 push pipeline 按 Deploy、Target 填 `production` 之後（Production 部署由 user 觸發，見 CLAUDE.md），確認 `cd-backend-production`、`cd-frontend-production` 都成功。只讀；失敗就停下回報。
- [ ] 3.8 [OPS:post][host-ops] api-production、web-production：跑健康檢查（`ops/host-ops.toml` 的 health），並以 L0 讀取 `ls -la <app_dir>` 確認本次上傳的檔案擁有者為 `website-deploy`。

## Workflow follow-up

- SDP-253：本單 Staging 與 Production 都部署成功後，刪除 Woodpecker 的 `deploy_ssh_key` 與主機的 `deploy` 帳號；刪帳號前要把 `deploy` 的 crontab（`db-backup.sh`、`docker-prune.sh`）與 GHCR 登入搬到 `website-deploy`，並拿掉文件中標了 SDP-253 的過渡期說明（`deploy_ssh_key`、crontab 搬移註記），secret 數量改回 10 個，`openspec/specs/host-disk-maintenance` 的過渡句一併刪除。
