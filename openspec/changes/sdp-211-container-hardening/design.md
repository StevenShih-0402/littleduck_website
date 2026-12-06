# Design：後端容器加固與 log 保存（SDP-211）

## Context

動機見 proposal.md。現況（2026-12-06 調查）：

| 項目 | 後端 api | 後端 db | 前端 web |
|------|---------|---------|---------|
| 映像 | `alpine:3.21`，沒有 `USER`，以 root 執行 | `postgres:16` 官方映像 | `node:24-alpine`，已 `USER node`（UID 1000） |
| compose | `backend/docker-compose.{prod,staging}.yml`、本機 `docker-compose.yml` | 同左 | `deploy/web/docker-compose.{prod,staging}.yml` |
| `read_only`、`cap_drop`、`security_opt` | 無 | 無 | 無 |
| `logging:` | 無（Docker 預設 `json-file`，不輪替） | 無 | 無 |
| 記憶體上限 Prod／Staging | 256M／128M | 512M／256M | 256M／192M |
| 執行期寫檔 | 無：Go 程式碼沒有 `os.Create`、`os.WriteFile`、上傳存檔，log 寫 stdout | 寫 `pgdata` volume | Next.js standalone；沒有 `next/image`、ISR、`revalidate`，`/runtime-config.js` 是 `force-dynamic` |

部署方式不變：CD 把 compose 檔上傳到主機，`deploy/ci/remote-deploy.sh` 執行 `docker compose up -d`，120 秒內等到 healthy 才更新 Nginx 站台。compose 設定改變時，`up -d` 會重建容器。

## Goals / Non-Goals

**Goals：**

- 後端 api 以非 root 執行，Staging、Production 的 api、web 套用唯讀根檔案系統、移除全部 capability、`no-new-privileges`。
- 所有服務（api、db、web）的 log 有輪替上限，不再無限成長。
- 本機能在執行驗證時觀察到上述設定，不必等部署。

**Non-Goals：**

- 不對 db（PostgreSQL）加 `read_only`、`cap_drop`（D5）。
- 不把 log 送到外部系統，也不保證 log 在容器重建（部署）後還在（D6，user 已確認為已知限制）。
- 不改 Woodpecker、Drone 的 compose（`deploy/woodpecker/`、`deploy/drone/`）。
- 不改 `frontend/Dockerfile`：已經是非 root。
- 不改 Go 程式碼、API。

## Decisions

### D1 後端映像以固定 UID 10001 的系統使用者執行

在 `backend/Dockerfile` 的執行階段建立系統群組與使用者（例：`addgroup -S -g 10001 app && adduser -S -D -H -u 10001 -G app app`），最後 `USER 10001:10001`。

- 用數字 UID：Kubernetes 的 `runAsNonRoot` 等工具只認數字，日後也方便在 compose 用 `user:` 對照。
- 10001 避開 alpine 內建帳號與 `node` 映像的 1000。
- `/server` 由 root 擁有、可執行即可，不必 `chown`：服務只讀 binary，不寫檔。
- 監聽 8080（大於 1024），不需要 `NET_BIND_SERVICE`。

替代方案：在 compose 用 `user: "10001:10001"`。不採用：映像本身仍以 root 為預設，其他地方（本機 `docker run`、未來的平台）不會自動受保護。

### D2 compose 加固寫法

api（三份後端 compose）與 web（兩份前端 compose）加上：

```yaml
read_only: true
tmpfs:
  - /tmp:size=16m,mode=1777          # web 另加 /app/.next/cache:size=32m,mode=1777
cap_drop:
  - ALL
security_opt:
  - no-new-privileges:true
```

- **cap_add 一項都不加**：api 監聽 8080、web 監聽 3000，都不需要特權埠；healthcheck 的 busybox `wget` 只做 TCP 連線，不需要 `NET_RAW`。
- **api 的 tmpfs 只放 `/tmp`**：程式不寫檔，`/tmp` 是給 Go 標準庫與未來需求的保險。
- **web 的 tmpfs 放 `/tmp` 與 `/app/.next/cache`**：目前沒有用到 Next.js 的圖片最佳化與 ISR，正常情況不會寫入；但 Next.js 在某些路徑（例如未預期的 fetch 快取）會嘗試寫 `.next/cache`，給它一個可寫的小空間，避免 `EROFS` 讓請求失敗。執行驗證時以容器 log 沒有 `EROFS` 確認。
- `mode=1777`：tmpfs 由 Docker 以 root 建立，明寫 1777 讓非 root 使用者（10001、node）能寫入，不依賴 Docker 預設值。
- 本機 `backend/docker-compose.yml` 的 api 也套用同樣設定（db 只加 `logging:`），讓執行驗證跑的就是加固後的設定，也讓開發時就能發現寫檔問題。

### D3 log：json-file，10m × 3

每個服務（api、db、web；本機 compose 也一樣）加：

```yaml
logging:
  driver: json-file
  options:
    max-size: "10m"
    max-file: "3"
```

- 每個容器最多約 30M，Production 與 Staging 共 5 個長駐容器（api、db、web × 兩環境，db 2 個），上限約 210M，相對於剩餘 16G 磁碟可忽略。
- 用 YAML 錨點（`x-logging: &default-logging`）在同一檔案內共用，避免每個服務各寫一份而漂移。

替代方案：`local` driver（有壓縮）。不採用：issue 指定 `json-file`，且 `docker logs` 與既有習慣都相同。

### D4 tmpfs 與主機記憶體

tmpfs 的頁面算在**寫入它的容器的記憶體 cgroup**，所以：

- 主機上「各容器記憶體上限合計」不變（runbook 第 3 節的 Production 1024M、前端 448M 判準不受影響）；
- tmpfs 真的被寫滿時，吃的是容器自己上限內的空間。最差情況：Staging web 上限 192M、`NODE_OPTIONS=--max-old-space-size=128`，扣掉 heap 剩約 64M，tmpfs 合計 48M 全部寫滿時可能 OOM。正常情況 tmpfs 不會被寫入，用量為 0。
- 因此 tmpfs 取小值（16m、32m），不加大容器上限。部署後由 `[OPS:post]` 量測 `docker stats` 與 `free -m`，並在 runbook 第 3 節記錄。

### D5 db 只加 log 設定

`postgres:16` 的 entrypoint 以 root 啟動，再用 `gosu` 降權，需要 `CHOWN`、`SETUID`、`SETGID`、`DAC_OVERRIDE`、`FOWNER` 等 capability；`read_only` 還要額外為 `/var/run/postgresql`、`/tmp` 加 tmpfs。資料庫出錯的回復成本遠高於 api、web，且 db 不加入 `mygo-edge`、不對外。本次只加 `logging:`，db 的加固留待另開 issue。

**user 已確認（2026-12-06）**：接受本決策，db 加固另開 issue，由主對話在最終報告提醒 user 建立。

### D6 log 保存的範圍

`json-file` 的 log 綁在容器上：`docker restart`、主機重開機後還在，但**部署時 `docker compose up -d` 重建容器，舊 log 會一起刪除**。issue 標題的「log 保存」若要涵蓋跨部署，`json-file` 做不到，需要改用 `journald` driver 或送到外部。本提案依 issue 原文使用 `json-file` 與輪替，不改 driver。

**user 已確認（2026-12-06）**：照 issue 原文用 `json-file`、只做輪替；部署時 log 隨容器重建刪除列為已知限制，寫進 runbook（任務 3.1）。

### D7 `deploy/web/` 與 `docs/` 由後端 Agent 修改

前端 Agent 的寫入範圍只有 `frontend/`，本次前端側只需要改 `deploy/web/` 的 compose，沒有 `frontend/` 內的變動，所以**沒有 `[FE]` 任務**。沿用 SDP-157、SDP-181 的做法：`deploy/web/`、`docs/` 由後端 Agent 改，寫入範圍需主對話暫時放寬。

**user 已確認（2026-12-06）**：主對話在主 repo 的 `CLAUDE.md` 暫時把「後端子目錄」放寬為加入 `deploy/web/` 與 `docs/deployment-runbook.md`，後端 Agent 做完後還原。任務 2.1、3.1 維持 `[BE]`。`.linear.md` 的 `repos` 只寫 `backend`。

### D8 部署後觀察只排 Staging

`[OPS:post]` 只有 api-staging、web-staging 兩項。Production 的 Deploy 不在本流程內，**user 已確認（2026-12-06）**由 user 在 Production 部署後自行用 `/ops` 對 api-production、web-production 做同樣的觀察。

## 資料流

```mermaid
flowchart LR
    %% 宣告區
    Merge(["合併到 main"])
    Bundle("CD 組部署包")
    Upload("上傳 compose 到主機")
    ComposeUp("docker compose up -d")
    subgraph Container["加固後的容器"]
        App("api／web 行程")
        RootFs[("唯讀根檔案系統")]
        Tmpfs[("tmpfs")]
        Stdout("stdout／stderr")
    end
    LogFile[("json-file 10m×3")]
    Healthy{"120 秒內 healthy？"}
    Sites(["更新 Nginx 站台"])
    Fail(["CD 失敗，站台不變"])

    %% 連線區
    Merge ==> Bundle ==> Upload ==> ComposeUp ==> App
    App -- "讀取" --> RootFs
    App -- "暫存寫入" --> Tmpfs
    App --> Stdout --> LogFile
    App ==> Healthy
    Healthy == "是" ==> Sites
    Healthy -- "否" --> Fail
```

- 寫入根檔案系統會得到 `EROFS`，讓 healthcheck 失敗時走「CD 失敗」分支，線上版本不受影響。
- tmpfs 的用量計入容器記憶體上限（D4）。
- 依據：`deploy/ci/remote-deploy.sh`、`deploy/ci/backend-bundle.sh`、`deploy/ci/frontend-bundle.sh`

## 前後端互動時序

本次不改 API，前後端的請求路徑與 SDP-157、SDP-181 相同；下圖標出加固設定在請求路徑上的位置，用於部署後確認服務仍能互通。

```mermaid
sequenceDiagram
    participant Browser as 瀏覽器
    participant Nginx as Nginx
    participant Web as web 容器
    participant Api as api 容器
    participant Db as db 容器

    Browser->>Nginx: GET /
    Nginx->>Web: 轉送
    Note over Web: 非 root、唯讀、無 capability
    Web-->>Browser: HTML 與 /runtime-config.js
    Browser->>Nginx: GET /api/v1/articles
    Nginx->>Api: 轉送
    Note over Api: UID 10001、唯讀、無 capability
    Api->>Db: SQL
    Db-->>Api: 資料
    Api-->>Browser: 200 JSON
    Note over Web,Db: stdout 寫入 json-file，10m×3 輪替
```

- Staging 的 `/api/` 由前端站台同源轉送；Production 由 `api.` 主機名轉送。
- 依據：`deploy/edge/web-staging.conf.template`、`deploy/edge/api.conf.template`

## 執行驗證觀察點

在 worktree 根目錄執行，接在 `CLAUDE.md`「## 執行驗證」的後端啟動之後。以下以 `P="ld-check-$(basename "$PWD")"`、`C=backend/docker-compose.yml` 簡寫。

**後端（本機 compose，已套用 D2、D3）：**

1. `docker compose -f $C -p "$P" exec -T api id -u` → `10001`
2. `docker inspect -f '{{.HostConfig.ReadonlyRootfs}} {{.HostConfig.CapDrop}} {{.HostConfig.CapAdd}} {{.HostConfig.SecurityOpt}}' "$(docker compose -f $C -p "$P" ps -q api)"` → `true [ALL] [] [no-new-privileges:true]`
3. `docker compose -f $C -p "$P" exec -T api sh -c 'touch /etc/probe; echo rc=$?; touch /tmp/probe && echo tmp=ok'` → 第一行 `touch` 錯誤訊息含 `Read-only file system`，接著 `rc=1`、`tmp=ok`
4. `for s in api db; do docker inspect -f '{{.HostConfig.LogConfig.Type}} {{index .HostConfig.LogConfig.Config "max-size"}} {{index .HostConfig.LogConfig.Config "max-file"}}' "$(docker compose -f $C -p "$P" ps -q $s)"; done` → 兩行都是 `json-file 10m 3`

**部署用 compose（設定檔檢查，不啟動）：**

5. `d=$(mktemp -d) && touch "$d/.env" && for f in backend/docker-compose.staging.yml backend/docker-compose.prod.yml; do cp "$f" "$d/c.yml"; LITTLEDUCK_API_IMAGE=x DB_USER=x DB_PASSWORD=x DB_NAME=x docker compose -f "$d/c.yml" config --format json | jq -c '[.services.api.read_only, .services.api.cap_drop, .services.api.security_opt, (.services.api.tmpfs|length), .services.api.logging.options, .services.db.logging.options]'; done; rm -rf "$d"` → 兩行都是 `[true,["ALL"],["no-new-privileges:true"],1,{"max-file":"3","max-size":"10m"},{"max-file":"3","max-size":"10m"}]`
6. `d=$(mktemp -d) && touch "$d/.env" && for f in deploy/web/docker-compose.staging.yml deploy/web/docker-compose.prod.yml; do cp "$f" "$d/c.yml"; LITTLEDUCK_WEB_IMAGE=x docker compose -f "$d/c.yml" config --format json | jq -c '[.services.web.read_only, .services.web.cap_drop, .services.web.security_opt, (.services.web.tmpfs|length), .services.web.logging.options]'; done; rm -rf "$d"` → 兩行都是 `[true,["ALL"],["no-new-privileges:true"],2,{"max-file":"3","max-size":"10m"}]`

**前端映像在加固設定下執行**（`CLAUDE.md` 的前端啟動是 `next start`，不經容器，所以另外以映像驗證；旗標與 `deploy/web/` 的 compose 相同）：

7. `docker build -q -t ld-check-web frontend >/dev/null && docker run -d --name ld-check-web -p 3101:3000 -e API_BASE_URL=http://localhost:18080 --read-only --tmpfs /tmp:size=16m,mode=1777 --tmpfs /app/.next/cache:size=32m,mode=1777 --cap-drop ALL --security-opt no-new-privileges:true --log-driver json-file --log-opt max-size=10m --log-opt max-file=3 ld-check-web >/dev/null && sleep 10 && for p in / /blog /runtime-config.js; do curl -s -o /dev/null -w '%{http_code} ' "localhost:3101$p"; done` → `200 200 200`
8. `docker exec ld-check-web sh -c 'id -u; touch /app/probe; echo rc=$?'; docker logs ld-check-web 2>&1 | grep -c EROFS` → `1000`、`touch` 錯誤訊息、`rc=1`，最後一行 `0`

觀察點 7、8 跑完後停止：`docker rm -f ld-check-web && docker image rm ld-check-web`。

部署後才能觀察的項目（主機上的 `docker exec id`、寫入失敗、`docker inspect`、CD smoke、記憶體量測）由 `tasks.md` 的 `[OPS:post]` 任務在 Staging 執行。

## 變異測試目標

無。本次只改 Dockerfile、compose 設定與文件，沒有權限判斷、狀態機等程式邏輯，行為由上方執行驗證觀察點直接確認。

## Risks / Trade-offs

- [非預期的寫檔路徑讓服務在唯讀下失敗] → 執行驗證觀察點 3、7、8 在本機先跑；Staging 部署失敗時 CD 不更新站台，依 runbook 第 6 節回滾。
- [tmpfs 寫滿導致容器 OOM] → 取小值、正常用量為 0（D4）；`[OPS:post]` 量測記憶體。
- [`cap_drop: ALL` 讓 healthcheck 的 `wget` 失敗] → busybox `wget` 不需要 capability；觀察點 2 之後的 healthy 狀態與 CLAUDE.md 的 `/health` 觀察點確認。
- [部署時 log 仍會隨容器重建消失] → D6，user 已確認為已知限制，寫進 runbook。
- [db 未加固] → D5，另開 issue。

## Migration Plan

1. 合併後 `cd-backend-staging`、`cd-frontend-staging` 自動以新設定重建 Staging 容器，CD 的健康檢查與 smoke 通過才算成功。
2. `[OPS:post]` 在 Staging 主機觀察加固與 log 設定、量測記憶體。
3. Production 依 runbook 第 5 節在 Woodpecker 按 Deploy `production`（不在本流程內）。
4. 回滾：依 runbook 第 6 節，以前一個 `<version>-<sha>` 映像與前一版 compose 重新部署。舊映像以 root 執行，在新 compose（唯讀、無 capability）下仍能啟動，因為服務本身不寫檔、不用特權埠；回滾時不必同時退 compose。
