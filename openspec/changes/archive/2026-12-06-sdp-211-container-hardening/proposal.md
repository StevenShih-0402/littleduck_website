# Proposal：後端容器加固與 log 保存（SDP-211）

## Why

SDP-190 第 5 項拆出。後端容器目前以 root 執行。Staging、Production 的 compose 沒有設 `read_only`、`cap_drop`、`no-new-privileges`，容器被攻破時可以改寫映像內的檔案，也保有 Docker 預設給的 capability。所有容器都沒有設 `logging:`，log 沒有輪替，會一直佔用主機磁碟（根目錄剩約 16G，見 `docs/deployment-runbook.md` 第 3 節）。

## What Changes

- **後端映像改用非 root 使用者**：`backend/Dockerfile` 的執行階段建立固定 UID／GID 的系統使用者（10001），以 `USER` 切換。服務監聽 8080，不需要 `NET_BIND_SERVICE`。
- **後端 api 服務加固**（`backend/docker-compose.prod.yml`、`docker-compose.staging.yml`，本機 `docker-compose.yml` 比照）：
  - `read_only: true`，只有 `/tmp` 用 `tmpfs`（16m）；
  - `cap_drop: [ALL]`，不加回任何 capability；
  - `security_opt: [no-new-privileges:true]`。
- **前端 web 服務比照加固**（`deploy/web/docker-compose.prod.yml`、`docker-compose.staging.yml`）：映像本來就以 `node` 使用者執行，不改 `frontend/Dockerfile`。compose 加上 `read_only`、`tmpfs`（`/tmp` 16m、`/app/.next/cache` 32m）、`cap_drop: [ALL]`、`no-new-privileges`。
- **log 輪替**：上述 compose 的每個服務（api、db、web）都加 `logging:`，driver 用 `json-file`，`max-size: 10m`、`max-file: 3`。
- **db（PostgreSQL）只加 `logging:`**，不加 `read_only`、`cap_drop`。原因見 design D5。
- **文件**：`docs/deployment-runbook.md` 補上加固設定、tmpfs 計入容器記憶體上限，以及 log 的保存範圍與查看方式。
- 非破壞性變更，不動 API。
- **不相容的 schema 變更**：無（沒有改 model）。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `backend-deployment`：新增「後端容器以最小權限執行」與「容器 log 輪替」兩項需求。
- `frontend-delivery`：新增「前端容器以最小權限執行並輪替 log」需求。

## Impact

### 預計修改的檔案範圍（供判斷能否與其他 issue 並行）

| 檔案 | 端 | 備註 |
|------|----|------|
| `backend/Dockerfile` | BE | 高風險樣式 `**/Dockerfile` |
| `backend/docker-compose.prod.yml` | BE | 高風險樣式 `backend/docker-compose*.yml` |
| `backend/docker-compose.staging.yml` | BE | 同上 |
| `backend/docker-compose.yml` | BE | 同上；本機與執行驗證用 |
| `deploy/web/docker-compose.prod.yml` | BE（寫入範圍需放寬） | 高風險樣式 `deploy/**` |
| `deploy/web/docker-compose.staging.yml` | BE（寫入範圍需放寬） | 同上 |
| `docs/deployment-runbook.md` | BE（寫入範圍需放寬） | 文件 |

- 不改 Go 程式碼、`frontend/` 程式碼、`.woodpecker/`、`deploy/ci/`。
- 與其他改到上列 compose、Dockerfile 或 runbook 第 2、3、6 節的 issue 不能並行。
- 風險等級：**高**（命中 `**/Dockerfile`、`backend/docker-compose*.yml`、`deploy/**`）。
- 部署影響：合併後 `cd-backend-staging`、`cd-frontend-staging` 會以新設定重建容器。設定錯誤時容器起不來，CD 在 120 秒健康檢查逾時後失敗，Nginx 站台不更新。回滾見 runbook 第 6 節。
- 主機記憶體：tmpfs 用量計入各容器既有的記憶體上限（cgroup），**不增加主機的上限合計**。見 design D4。
