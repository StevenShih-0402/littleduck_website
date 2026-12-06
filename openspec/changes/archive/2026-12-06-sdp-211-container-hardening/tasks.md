# Tasks

本次沒有 `[FE]` 任務（`frontend/` 內沒有變動，見 design D7），也不改 Go 程式碼。`[BE]` 任務改的是 `backend/` 的 Dockerfile 與 compose，以及 repo 根目錄的 `deploy/web/`、`docs/`（與 SDP-157、SDP-181 相同，**後端 Agent 的寫入範圍需主對話暫時放寬到 `deploy/web/`、`docs/deployment-runbook.md`**）。後端 Agent 做完直接交 `integrating`。

指令在 worktree 根目錄執行。`go test`／`gofmt`／`go vet` 仍要在 `backend/` 跑一次，確認沒有意外改動。觀察點編號指 design.md「## 執行驗證觀察點」。

## 1. 後端映像與 compose

- [x] 1.1 [BE] `backend/Dockerfile` 執行階段建立 UID／GID 10001 的系統使用者並 `USER 10001:10001`，更新檔頭註解（design D1）。驗證：`docker build -q -t ld-sdp211-api backend` 成功；`docker run --rm --entrypoint id ld-sdp211-api -u` 輸出 `10001`；驗完 `docker image rm ld-sdp211-api`。 — backend/Dockerfile 新增 UID/GID 10001 使用者並 USER 10001:10001，id -u 驗證為 10001
- [x] 1.2 [BE] `backend/docker-compose.prod.yml`、`docker-compose.staging.yml`：api 加 `read_only`、`tmpfs: /tmp:size=16m,mode=1777`、`cap_drop: [ALL]`、`security_opt: [no-new-privileges:true]`；api、db 都加 `logging`（`json-file`、`max-size: "10m"`、`max-file: "3"`，以檔內 `x-logging` 錨點共用）；db 不加其他加固（design D2、D3、D5）。更新檔頭註解。驗證：觀察點 5 兩行輸出都符合預期；未設 `LITTLEDUCK_API_IMAGE` 時 `docker compose config` 仍失敗。 — prod、staging compose 加 read_only、tmpfs、cap_drop、no-new-privileges 與共用 logging 錨點，觀察點 5 符合
- [x] 1.3 [BE] 本機 `backend/docker-compose.yml` 比照 1.2（api 加固＋api、db 的 `logging`），讓執行驗證跑加固後的設定（design D2）。驗證：依 `CLAUDE.md`「## 執行驗證」啟動後端，`/health` 與 `/api/v1/articles` 觀察點通過，觀察點 1–4 全部符合預期；`docker compose ... logs api` 沒有 `read-only file system`；驗完執行停止指令。在 `backend/` 跑 `go test ./...`、`gofmt -l .`（無輸出）、`go vet ./...`。 — 本機 compose 比照加固，觀察點 1–4 符合、/health 與 articles 通過，go test／gofmt／go vet 通過

## 2. 前端 compose（deploy/web/，由後端 Agent 修改）

- [x] 2.1 [BE] `deploy/web/docker-compose.prod.yml`、`docker-compose.staging.yml`：web 加 `read_only`、`tmpfs`（`/tmp:size=16m,mode=1777`、`/app/.next/cache:size=32m,mode=1777`）、`cap_drop: [ALL]`、`security_opt: [no-new-privileges:true]`、`logging`（同 1.2）；記憶體上限與 `NODE_OPTIONS` 不變；更新檔頭註解（design D2、D3、D4）。驗證：觀察點 6 兩行輸出都符合預期；觀察點 7、8 以 `frontend/` 映像在相同旗標下執行，`/`、`/blog`、`/runtime-config.js` 都 200、`id -u` 為 `1000`、寫 `/app/probe` 失敗、log 沒有 `EROFS`；驗完執行觀察點後的停止指令。 — deploy/web 兩份 compose 加固，觀察點 6、7、8 符合

## 3. 文件

- [x] 3.1 [BE] `docs/deployment-runbook.md`：第 2、3 節補一段「容器加固」（api、web 的唯讀根檔案系統、tmpfs 路徑與大小、`cap_drop: ALL`、`no-new-privileges`，db 未加固的理由）；第 3 節記憶體段落補上「tmpfs 用量計入容器記憶體上限，不改變上限合計」；新增 log 說明（`json-file` 10m×3、`docker logs` 查看、`docker restart` 後保留、部署重建容器後清空）（design D4、D6）。驗證：`grep -n 'tmpfs' docs/deployment-runbook.md` 至少 2 筆；`grep -n 'max-size' docs/deployment-runbook.md` 至少 1 筆；文件中的 tmpfs 大小與 log 參數和 compose 檔一致（以閱讀 diff 確認）。 — runbook 補容器加固與 log 說明、tmpfs 計入記憶體上限

## 4. 維運

Staging 由合併後的 `cd-backend-staging`、`cd-frontend-staging` 自動部署，以下任務只做部署後的觀察與量測，不另外部署。Production 的 Deploy 不在本流程內（見 `CLAUDE.md`），部署後由 user 自行以 `/ops` 觀察（design D8）。

- [ ] 4.1 [OPS:post][host-ops] api-staging：確認 `cd-backend-staging` 已以本次 commit 的映像部署完成後，觀察 `littleduck-api-staging`：`docker exec ... id -u` 不是 `0`；在容器內寫入 tmpfs 以外的路徑（例：`/etc/probe`）失敗、寫 `/tmp/probe` 成功；`docker inspect` 的 `ReadonlyRootfs`、`CapDrop`、`SecurityOpt`、`LogConfig`（`littleduck-api-staging` 與 `littleduck-db-staging`）符合 design D2、D3；跑健康檢查（ops/host-ops.toml 的 health），並記錄 CD smoke 階段的結果。
- [ ] 4.2 [OPS:post][host-ops] web-staging：確認 `cd-frontend-staging` 已部署完成後，觀察 `littleduck-web-staging`：`id -u` 不是 `0`、寫 `/app/probe` 失敗、`docker inspect` 的加固與 log 設定符合 design D2、D3、`docker logs` 沒有 `EROFS`；跑健康檢查（ops/host-ops.toml 的 health）；量測主機 `free -m` 與 `docker stats --no-stream`，依 runbook 第 3 節判準（`available` − 448M ≥ 1024M）判定，結果回報主對話（由主對話決定是否另開文件更新）。
