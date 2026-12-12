## Context

- 主機（Hetzner，SDP-249 改名 `littleduck-host`）由 mygo 與 website 共用。SDP-249 建了 `website-deploy` 帳號，把 website 的 `/opt/littleduck-api*`、`/opt/littleduck-web*` 改為它擁有；過渡期舊 `deploy` 帳號加入 `website-deploy` 群組，所以目前 CD 仍以 `deploy` 照常部署。
- SDP-252 新增了 Woodpecker secret `website_deploy_ssh_key`（`push`、`deployment`，限定 `appleboy/drone-scp`、`appleboy/drone-ssh`），`deploy_ssh_key` 保留。目前四份 `cd-*.yaml` 共 8 處 `username: deploy` 與 8 處 `from_secret: deploy_ssh_key`。
- `ops/host-ops.toml` 四筆主機都用 ssh 別名 `littleduck-hetzner`。`ldops` 只讀這個別名，連線帳號、IP、金鑰寫在 user 本機 `~/.ssh/config`。
- `deploy/woodpecker/docker-compose.yml` 沒有 `logging:`；前後端 compose 用 `x-logging: &default-logging` 錨點（SDP-211）。Woodpecker 的 compose 不經 CD 部署，是 user 依 runbook 第 1 節手動放到 `/opt/woodpecker` 再 `docker compose up -d`。`ops/host-ops.toml` 沒有指向 `/opt/woodpecker` 的主機，`ldops` 不能 `put` 到那裡。
- SDP-251 的 comment（2026-12-11）：`deploy` 寫進 `/opt/littleduck-api-staging` 的檔案擁有者是 `deploy:website-deploy`、權限 644，群組不能寫。改用 `website-deploy` 後直接覆寫這些檔案會 `Permission denied`。user 決定以 root 重跑 mygo_v2_anon 的 `create-deploy-accounts.sh --apply` 校正擁有者。
- CD 的 `remote-deploy.sh` 以登入帳號執行 `docker compose pull`（要能讀 GHCR）、`docker compose up -d`，最後跑 `install-sites.sh` 寫入 `/opt/edge-sites` 並在 mygo 的 Nginx 容器裡 reload。SDP-249 的調查指出 GHCR 登入目前在 `deploy` 帳號上。

## Goals / Non-Goals

**Goals:**
- 四條 CD 都以 `website-deploy` 加上 `website_deploy_ssh_key` 連線，repo 裡（不含歸檔與其他 issue 的變更目錄）找不到 `username: deploy` 和 `littleduck-hetzner`。
- `ldops host-ops` 改走 `littleduck-host-website` 別名。
- Woodpecker server／agent 的 log 輪替寫進 repo，並套用到主機。
- 合併前把主機端前置確認完，合併後前後端 Staging 與 Production 各部署成功一次。

**Non-Goals:**
- 不刪 `deploy_ssh_key`、不刪 `deploy` 帳號，也不搬 `deploy` 帳號的 crontab（`db-backup.sh`、`docker-prune.sh`）：屬 SDP-253。文件先寫成 `website-deploy` 的目標狀態並加過渡註記（決策 5）。`website-deploy` 的 GHCR 登入只在 3.3 拉取失敗時才由 user 補上。
- 不改 `ops/host-ops.example.toml`（通用範例，本來就沒有 `littleduck-hetzner`），也不改 `docs/ops-agents.md`（ops kit 的通用說明）。
- 不改 `openspec/changes/archive/**`（歷史紀錄），也不改另一個進行中的 `openspec/changes/sdp-215-security-cleanup/`。
- 不改 `appleboy/drone-scp`、`drone-ssh` 映像名稱。
- 不新增 `ops/host-ops.toml` 的 Woodpecker 主機（見決策 4）。

## 資料流

切換後 CD 與維運連到主機的路徑：

```mermaid
flowchart LR
    %% 宣告區
    subgraph Woodpecker["Woodpecker"]
        CdPipeline(["cd-*.yaml"])
        NewSecret[("website_deploy_ssh_key")]
        OldSecret[("deploy_ssh_key")]
        ScpSsh("scp／ssh plugin")
    end
    subgraph Local["user 本機"]
        Ldops("ldops host-ops")
        HostOpsToml[("ops/host-ops.toml")]
        SshConfig[("~/.ssh/config")]
    end
    subgraph Host["littleduck-host"]
        WebsiteUser("website-deploy 帳號")
        DeployDirs[("/opt/littleduck-api*、web*")]
        EdgeSites[("/opt/edge-sites")]
        Docker("docker compose")
        WoodpeckerDir[("/opt/woodpecker")]
    end
    Ghcr[("GHCR")]

    %% 連線區
    CdPipeline ==> ScpSsh
    NewSecret ==> ScpSsh
    OldSecret -. "不再引用，SDP-253 刪除" .-> ScpSsh
    ScpSsh == "username: website-deploy" ==> WebsiteUser
    WebsiteUser ==> DeployDirs
    WebsiteUser ==> Docker
    Docker -- "pull" --> Ghcr
    WebsiteUser --> EdgeSites
    HostOpsToml -- "littleduck-host-website" --> Ldops
    SshConfig --> Ldops
    Ldops --> WebsiteUser
    WoodpeckerDir -. "手動套用 compose" .-> Docker
```

- 粗線是 CD 的部署主線；`ldops` 的連線帳號由 `~/.ssh/config` 的 `littleduck-host-website` 別名決定（應為 `website-deploy`）。
- `website-deploy` 要能寫部署目錄、`/opt/edge-sites`，能用 docker，能從 GHCR 拉映像。這些是合併前的前置（任務 3.3）。

依據：`.woodpecker/cd-*.yaml`、`deploy/ci/remote-deploy.sh`、`deploy/edge/install-sites.sh`、`ops/host-ops.toml`、`deploy/woodpecker/docker-compose.yml`

## 互動時序

本次沒有前後端 API 互動，改畫切換當天 user、主對話、Woodpecker 與主機之間的順序。

```mermaid
sequenceDiagram
    actor User as user
    participant Main as 主對話
    participant Wp as Woodpecker
    participant Host as 主機

    Note over User,Host: 合併前（OPS:pre）
    Note left of User: ~/.ssh/config 新增別名
    User->>Host: 以 root 重跑 create-deploy-accounts.sh --apply
    User->>Host: 以 website-deploy 確認寫入、docker、GHCR
    Host-->>User: ok

    Note over User,Host: 合併（高風險，user 回覆「合併」）
    Main->>Wp: 合併到 main
    Wp->>Host: cd-*-staging 以 website-deploy 上傳與部署
    Host-->>Wp: healthy，install-sites 完成
    Wp-->>Main: staging 兩條成功

    Note over User,Host: 合併後（OPS:post）
    Main->>Host: ldops 健康檢查 staging（新別名）
    User->>Host: 套用 Woodpecker compose，docker inspect
    User->>Wp: Deploy production
    Wp->>Host: cd-*-production 以 website-deploy 部署
    Wp-->>Main: production 兩條成功
    Main->>Host: ldops 健康檢查 production
```

- Woodpecker compose 要在 Staging CD 跑完之後、Production Deploy 之前套用：重建 agent 會中斷執行中的 pipeline；之後的 Production 部署順便證明重建後的 agent 正常。

依據：`.woodpecker/cd-*.yaml`、`docs/cicd.md`、`docs/deployment-runbook.md`、`.claude/commands/ship-issue.md`

## Decisions

1. **`from_secret` 一起換成 `website_deploy_ssh_key`。** issue 原文只寫改 `username`，並說合併前要「更換」`deploy_ssh_key`。SDP-252 實際的做法是新增 `website_deploy_ssh_key`、保留 `deploy_ssh_key`（避免覆寫後到本單合併前的空窗），`docs/cicd.md` 與 SDP-252 的 tasks 也寫明「SDP-251 把 `.woodpecker/cd-*.yaml` 改為 `from_secret: website_deploy_ssh_key`」。只改 `username` 會用 `deploy` 的私鑰登入 `website-deploy`，一定失敗。
2. **log 設定沿用 `x-logging` 錨點寫法。** 與 `backend/docker-compose.prod.yml`、`deploy/web/docker-compose.prod.yml` 相同，`max-size`、`max-file` 以字串寫。替代方案是兩個服務各寫一份 `logging:`，重複且容易不一致。
3. **主機端前置放 `[OPS:pre]`，全部手動。** 合併就會觸發 Staging CD，所以檔案擁有者、`/opt/edge-sites` 寫入、GHCR 讀取都要在合併前確認。這些需要 root 或 user 的私鑰、或要用新別名連線（合併前主 repo 的 `ops/host-ops.toml` 還是舊別名），所以照 user 決定寫成「— 手動：」單行指令。
4. **Woodpecker compose 的套用寫成手動。** `ops/host-ops.toml` 沒有指向 `/opt/woodpecker` 的主機，`ldops put` 只能寫各主機的 `app_dir`。替代方案是新增一筆 Woodpecker 主機（`app_dir = "/opt/woodpecker"`、`containers` 為兩個 Woodpecker 容器、`deny_paths` 含 `/opt/woodpecker/.env`），讓 host-ops 以 L2 計畫 `put` 並重建；這會擴大維運 Agent 的範圍。user 已決定維持手動，不新增主機。
5. **文件全面改成 `website-deploy`（user 決定）。** 除了「CD 用哪個帳號、哪個 secret」，`docs/deployment-runbook.md`（前置條件、初次建置的 `chown`、部署金鑰、GHCR、回滾的 `ssh`、Staging 帳密檔說明）、`docs/db-backup-runbook.md`、`docs/disk-maintenance-runbook.md`，以及 `deploy/backup/db-backup.sh`、`deploy/maintenance/journald-littleduck.conf` 的註解一併改。例外是主機現況在 SDP-253 前還不會變的兩件事：`deploy_ssh_key` 仍存在、crontab（`db-backup.sh`、`docker-prune.sh`）仍在 `deploy` 帳號底下。這兩處寫成 `website-deploy` 的目標狀態，並加上「SDP-253 搬移／刪除前仍在 `deploy`」的註記，讓文件不和主機現況矛盾。規格同步：`edge-sites` 的執行帳號改成 `website-deploy`；`host-disk-maintenance` 的排程帳號改成 `website-deploy`，並保留同樣的過渡句。
   - 替代方案是本單就把 crontab 搬到 `website-deploy`。但 SDP-249 已把搬移列為刪除 `deploy` 帳號前的檢查項，user 也沒有要求本單搬，所以留給 SDP-253。
6. **寫入範圍。** 這些 `[BE]` 任務改的是 `.woodpecker/`、`ops/`、`deploy/`、`docs/`，主對話已把主 repo `CLAUDE.md` 的「後端子目錄」暫時放寬（比照 SDP-254）。沒有 Go 程式碼，`go test`、`gofmt` 不適用，驗證寫在各任務內。

## Risks / Trade-offs

- **[覆寫 `deploy` 留下的檔案被拒]** 644 且擁有者為 `deploy` 的檔案，`website-deploy` 改寫不了，Staging CD 的 `upload` 會失敗。→ 任務 3.2 以 root 重跑帳號腳本校正，3.3 以 `website-deploy` 身分 `find ... ! -writable` 確認部署目錄最上層沒有改寫不了的檔案。production 的目錄同樣檢查。
- **[`website-deploy` 拉不到 GHCR 映像]** GHCR 登入目前在 `deploy` 帳號上；package 若是 private，`docker compose pull` 會失敗。→ 3.3 以 `website-deploy` 實際 `docker pull` 一次。失敗時要先替 `website-deploy` 做 `docker login ghcr.io`（user 手動，PAT 只需 `read:packages`），再合併。
- **[`/opt/edge-sites`、`/opt/woodpecker` 不在帳號腳本的範圍]** SDP-249 的 `website-deploy` 只寫 website 的部署目錄。`install-sites.sh` 寫不進 `/opt/edge-sites` 時，容器已 healthy 但站台不會更新，CD 判定失敗。→ 3.3 用 `test -w` 確認；不可寫時停下，由 user 以 root 處理後再合併。
- **[ldops 被鎖在外面]** 合併後主 repo 的 `ops/host-ops.toml` 改用新別名，本機沒有這個別名時 `ldops host-ops` 全部連不上。→ 3.1 在合併前建好別名並以 `BatchMode` 確認。
- **[重建 Woodpecker agent 中斷 pipeline]** → 3.6 排在 Staging 兩條成功之後、Production Deploy 之前執行。
- **[文件先於主機現況]** 文件改成 `website-deploy` 後，crontab 在 SDP-253 搬移前實際仍在 `deploy` 底下。→ 相關句子都加上 SDP-253 的過渡註記，`host-disk-maintenance` 規格也寫明過渡期。手動指令改用 `website-deploy@<主機>`，在 SDP-249 的帳號配置下可以操作 website 的目錄與 docker。
- **[失敗回滾]** CD 失敗時 revert 本 PR 即回到 `deploy` + `deploy_ssh_key`（兩者在 SDP-253 前都還在），revert 合併後的 Staging CD 會以舊帳號重新部署。

## Migration Plan

1. 合併前：3.1（別名）→ 3.2（root 校正擁有者）→ 3.3（以 `website-deploy` 確認權限、docker、GHCR）。
2. user 回覆「合併」後合併；Staging CD 自動以 `website-deploy` 部署。
3. 3.4 確認 Staging pipeline 成功 → 3.5 `ldops` 以新別名跑 Staging 健康檢查 → 3.6 套用 Woodpecker compose 並 `docker inspect` → user 按 Deploy production → 3.7 確認 Production pipeline 成功 → 3.8 Production 健康檢查。
4. 回滾：revert 本 PR；Woodpecker compose 回滾時把舊版放回 `/opt/woodpecker` 再 `docker compose up -d`。
5. 之後：SDP-253 刪除 `deploy_ssh_key` 與 `deploy` 帳號（含搬 crontab），並拿掉文件中標了 SDP-253 的過渡註記。

## 執行驗證觀察點

無。本次不改 `backend/`、`frontend/` 的執行期程式碼，把產品在本機跑起來看不到差異；CLAUDE.md 的通用觀察點照跑即可。CD 帳號切換只有在合併後的真實 Woodpecker 上才觀察得到，由維運任務 3.4–3.8 確認（pipeline 狀態、健康檢查、`docker inspect` 的 log 設定），記在 `handoff.md` 的「## 維運紀錄」。

設定檔的靜態檢查（`git grep`、`woodpecker-cli lint`、YAML 解析）寫在任務 1.1–1.3 的驗證欄。

## 變異測試目標

無。本次只改 CI／CD 設定、維運設定與文件，沒有權限判斷、狀態機等程式邏輯，也沒有對應的測試可做變異。
