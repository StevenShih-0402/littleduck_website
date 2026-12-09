# Design：sdp-254-staging-htpasswd-move

## Context

動機見 proposal.md「Why」。現況：

- mygo-v2 的 Nginx 容器有兩個跟本變更有關的掛載：
  - 主機 `/opt/edge-sites` 掛在容器 `/etc/nginx/edge-sites`，並 `include *.conf`。這是 CD（`deploy` 帳號）寫入站台設定的目錄。
  - 主機 `/opt/mygo-v2-auth` 唯讀掛在容器 `/etc/nginx/auth`，放 mygo 自己的 `staging.htpasswd`。這個目錄目前是 `root:root 755`，`deploy` 不能寫入。
- 兩個 Staging 樣板的 `auth_basic_user_file` 都指向 `/etc/nginx/edge-sites/littleduck-staging.htpasswd`，主機上的檔案是 `root:root 644`。
- 推到 `main` 會觸發 `cd-backend-staging`、`cd-frontend-staging`，兩條都沒有路徑篩選。它們渲染樣板、在主機執行 `install-sites.sh`，最後跑 `smoke-*.sh`。設了 `SMOKE_BASIC_AUTH` 時，smoke 會檢查「帶帳密 2xx、不帶帳密 401」。
- `install-sites.sh` 的帳密檔檢查從 conf 抓 `auth_basic_user_file` 的路徑，以 `docker exec … test -f` 在容器內檢查。檢查邏輯跟路徑無關。
- Nginx 容器設了 `cap_drop: ALL`，沒有 `CAP_DAC_OVERRIDE`，即使以 root 執行，讀檔也只能依一般的檔案權限（issue Agent notes）。
- 維運 Agent（host-ops）經 `ldops` 以 `deploy` 帳號登入，沒有 sudo（`docs/ops-agents.md`、runbook 第 0 節）。`ops/host-ops.toml` 的 `read_paths` 沒有 `/opt/edge-sites` 或 `/opt/mygo-v2-auth`。

## Goals / Non-Goals

**Goals：**
- Staging 帳密檔改放在秘密專用目錄 `/opt/mygo-v2-auth`，站台設定目錄 `/opt/edge-sites` 不再有任何秘密。
- 搬移期間 Staging 的 Basic Auth 一直有效，不出現 500，也不會不經驗證就放行。
- 本機測試腳本與文件跟新配置一致。

**Non-Goals：**
- 不改 `install-sites.sh` 的檢查邏輯，例如把 `test -f` 改成檢查 Nginx 讀得到檔案。權限錯誤會在部署後的 smoke 抓到，見「Risks」。
- 不改 mygo-v2 的 compose 或掛載（那是 mygo_v2_anon 的範圍）。
- 不輪替 Staging 帳密、不改 Woodpecker secret。
- 不處理 SDP-176、SDP-249 的其他範圍，例如建立部署帳號、調整 `/opt/edge-sites` 的權限。

## Decisions

### 決策 1：容器內路徑用 `/etc/nginx/auth/littleduck-staging.htpasswd`

沿用 mygo 已有的唯讀掛載，不新增掛載。檔名保留 `littleduck-` 前綴，跟 mygo 的 `staging.htpasswd` 區分。

- 考慮過：另建 `/opt/littleduck-auth` 並新增掛載。這要改 mygo_v2_anon 的 compose，跨 repo，而且沒有額外好處。不採用。

### 決策 2：擁有者與權限以 `--reference` 比照 mygo 的 `staging.htpasswd`

issue 指出 SDP-249 design 寫的權限（`root:101 0750`）跟現況（`root:root 755`）不一致，而且 Nginx 容器 `cap_drop: ALL`，權限設錯會讓 Staging 驗證失效。mygo 的 `staging.htpasswd` 目前讀得到，所以複製時用 `chown --reference`、`chmod --reference` 直接套用它的擁有者與權限，不另外寫死數值。之後要確認權限，就比對兩檔 `stat` 的結果。

- 考慮過：沿用舊檔的 `644`。不一定跟 mygo 的權限策略一致，而且 SDP-249 收緊權限時兩檔可能分歧。不採用。

### 決策 3：主機搬檔由 user 以 root 手動執行，寫成 `[OPS]` 任務並附 ` — 手動：` 指令

host-ops 已啟用，但以 `deploy` 帳號登入、沒有 sudo，所以不能寫入 `root:root 755` 的 `/opt/mygo-v2-auth`，也不能 `chown`。兩個目錄也不在 `read_paths` 內。依 `ops/host-ops.toml` 的設定，`ssh` 不允許寫成 root。所以複製、驗證、刪除三步都由 user 以 root 執行，任務行附上照抄就能執行的單行指令。只有「確認兩條 Staging CD pipeline 成功」可以交給已啟用的 service-ops（woodpecker），這一步不需要 root。

### 決策 4：新舊路徑重疊的順序

1. `[OPS:pre]`（PR 前審查通過後、開 PR 前，也就一定在合併前）：把檔案複製到新路徑，保留舊檔。這時線上設定仍讀舊路徑，不受影響。
2. 合併 → CD 自動渲染並安裝新設定。`install-sites.sh` 在容器內確認新路徑有檔案，`nginx -t` 後 reload。smoke 驗證帳密。
3. `[OPS:post]`：確認 pipeline 成功，再以真實帳密手動 curl 兩站。
4. `[OPS:post]`：驗證通過才刪舊檔。

刪舊檔之前，revert 這個 PR 就能立刻回到舊路徑。

### 決策 5：測試腳本把帳密檔放到 `/etc/nginx/auth`，不放站台目錄

`test-staging-auth.sh` 讓站台目錄掛載（`/etc/nginx/edge-sites`）裡沒有帳密檔，只在容器的 `/etc/nginx/auth/` 產生帳密檔。樣板如果還引用舊路徑，「帶帳密 → 200」的案例會失敗（Nginx 回 500）。這個測試同時是防止退回舊路徑的回歸測試。`test-install-sites.sh` 的假容器與測試 conf 也改用新路徑，跟主機配置一致。

## 資料流

```mermaid
flowchart LR
    %% 宣告區
    Templates("Staging 樣板")
    CdPipeline("cd-*-staging")
    InstallSites("install-sites.sh")
    EdgeSitesDir[("/opt/edge-sites")]
    AuthDir[("/opt/mygo-v2-auth")]
    RootUser("user 以 root 複製")
    OldFile[("舊帳密檔")]
    Nginx("mygo Nginx")
    Upstream(["Staging upstream"])

    %% 連線區
    Templates ==> CdPipeline
    CdPipeline ==> InstallSites
    InstallSites ==> EdgeSitesDir
    EdgeSitesDir == "include *.conf" ==> Nginx
    OldFile -. "OPS:pre 複製" .-> RootUser
    RootUser --> AuthDir
    AuthDir -- "唯讀掛載 /etc/nginx/auth" --> Nginx
    InstallSites -. "容器內 test -f" .-> Nginx
    Nginx ==> Upstream
```

- 舊帳密檔是 `/opt/edge-sites/littleduck-staging.htpasswd`，最後一個 `[OPS:post]` 刪除。
- 依據：`deploy/edge/install-sites.sh`、`deploy/edge/*-staging.conf.template`、`deploy/ci/remote-deploy.sh`、`.woodpecker/cd-*-staging.yaml`

## 互動時序

本次沒有前後端互動（不改 API 與前端程式），所以這裡改畫兩張時序圖：一張是搬移期間的部署與驗證順序，一張是 Staging 請求的驗證流程。

### 搬移順序

```mermaid
sequenceDiagram
    participant User as user（root）
    participant Host as 主機檔案
    participant Repo as GitHub main
    participant CD as cd-*-staging
    participant Nginx as mygo Nginx

    User->>Host: 複製到 /opt/mygo-v2-auth
    Note over User,Host: OPS:pre，舊檔保留
    User->>Repo: 回覆「合併」
    Repo->>CD: push 觸發
    CD->>Nginx: 容器內 test -f 新路徑
    CD->>Nginx: 放 conf、nginx -t、reload
    CD->>Nginx: smoke：帶帳密 2xx、不帶 401
    User->>Nginx: 手動 curl 兩站
    Note over User,Nginx: OPS:post 驗證
    User->>Host: 刪除 /opt/edge-sites 舊檔
```

### Staging 請求驗證

```mermaid
sequenceDiagram
    participant Browser as 瀏覽器
    participant Nginx as mygo Nginx
    participant AuthFile as 帳密檔
    participant Upstream as Staging upstream

    Browser->>Nginx: HTTPS 請求帶 Basic Auth
    Nginx->>AuthFile: 讀 /etc/nginx/auth/littleduck-staging.htpasswd
    alt 帳密正確
        Nginx->>Upstream: proxy_pass
        Upstream-->>Nginx: 2xx
        Nginx-->>Browser: 2xx
    else 帳密錯誤或未帶
        Nginx-->>Browser: 401
    else 檔案讀不到
        Nginx-->>Browser: 500
    end
```

- 前端 Staging 帶有效通行 cookie 時跳過 Basic Auth，行為不變，圖中省略。綠界通知路徑同樣不變。
- 依據：`deploy/edge/api-staging.conf.template`、`deploy/edge/web-staging.conf.template`

## Risks / Trade-offs

- [新檔權限讓 Nginx 讀不到，Staging 全部回 500] → 用 `--reference` 套用 mygo 現行可用的權限。複製後比對兩檔 `stat`，並在容器內確認看得到檔案。`install-sites.sh` 的 `test -f` 抓不到「讀不到」的情況，但部署後的 smoke 會失敗（2xx 檢查不過），而且舊檔還在，revert PR 就能恢復。
- [忘了在合併前複製] → CD 的 `install-sites.sh` 以「帳密檔 … 不存在」中止，不放新設定，線上仍用舊設定。補複製後在 Woodpecker 重跑兩條 pipeline。
- [mygo 的 Nginx 沒有掛載 `/opt/mygo-v2-auth`] → `[OPS:pre]` 指令會在容器內 `test -f`，失敗就停下，不要合併。
- [mygo 日後調整 `staging.htpasswd` 的權限] → runbook 的輪替步驟同樣以 `--reference` 套用，兩檔保持一致。
- [刪舊檔太早] → 刪除排在 `[OPS:post]` 驗證之後，任務行寫明前提條件。

## Migration Plan

1. `[OPS:pre]` 複製並確認（tasks 3.1）。
2. 合併 → `cd-backend-staging`、`cd-frontend-staging` 自動部署並跑 smoke（tasks 3.2 確認）。
3. 手動 curl 驗證兩站（tasks 3.3）。
4. 刪舊檔並確認 `/opt/edge-sites` 沒有 `*.htpasswd`（tasks 3.4）。

**Rollback**：刪舊檔之前，revert PR 並合併，兩條 Staging pipeline 重跑後回到舊路徑。新檔留著無害。刪舊檔之後才需要回滾的話，以 root 把新檔複製回 `/opt/edge-sites/littleduck-staging.htpasswd`（`chmod 644`），再 revert。

## 執行驗證觀察點

本變更不改執行期程式，`CLAUDE.md`「## 執行驗證」的通用觀察點照常跑，結果應跟 main 相同。以下是本次特有的觀察點，在 worktree 根目錄執行，需要本機 Docker：

1. `sh deploy/edge/test-staging-auth.sh` → 輸出含 `nginx -t 通過`，最後一行 `ALL PASS`，結束碼 0。帳密檔只放在容器 `/etc/nginx/auth/`，這也驗證樣板引用的是新路徑。
2. `sh deploy/edge/test-install-sites.sh` → 五個案例全部 `PASS:`，最後一行 `ALL PASS`，結束碼 0。
3. `grep -rn 'edge-sites/[^ ]*htpasswd' deploy/edge docs` → 沒有輸出（樣板、腳本、文件都不再引用舊路徑）。

## 變異測試目標

無。理由：本次只改設定路徑字串、測試腳本與文件，沒有新增或修改權限判斷、狀態機之類的邏輯。`install-sites.sh` 的檢查邏輯不變，SDP-168 已驗證過。本專案也尚未設定變異測試指令。tasks 1.4 用一次手動的暫時變異（把樣板改回舊路徑時測試必須失敗）確認回歸測試有效。
