# backend-deployment Specification

## Purpose
Docker 映像檔打包與 docker-compose 本機環境（PostgreSQL），為 GCP 部署做準備

## Requirements

### Requirement: 後端可打包為 Docker 映像檔
後端 SHALL 提供 multi-stage Dockerfile：build 階段編譯 Go binary，run 階段以最小映像執行；映像 MUST 僅透過環境變數取得組態。

#### Scenario: 映像可建置並執行
- **WHEN** 執行 `docker build` 後以必要環境變數 `docker run`
- **THEN** 容器啟動並可回應 `GET /health`

### Requirement: docker-compose 本機環境
專案 SHALL 提供 docker-compose 定義 api 與 PostgreSQL 服務：資料庫資料 MUST 以 volume 持久化，api 服務由 compose 注入環境變數。

#### Scenario: 一鍵啟動完整環境
- **WHEN** 執行 `docker compose up`
- **THEN** PostgreSQL 與 api 服務啟動，api 完成 DB 連線與 AutoMigrate 並可服務請求

#### Scenario: 資料持久化
- **WHEN** `docker compose down` 後再次 `up`（未刪 volume）
- **THEN** 資料庫既有資料仍存在

### Requirement: 後端容器以最小權限執行
後端映像 SHALL 以非 root 使用者（UID 非 0）執行服務。Staging、Production 與本機 compose 的 api 服務 MUST 設定唯讀根檔案系統，只有 `/tmp` 以 tmpfs 提供寫入；MUST 移除全部 Linux capability 且不加回任何一項；MUST 禁止行程取得新權限（`no-new-privileges`）。加固後 api 服務 MUST 仍能通過健康檢查並服務請求。

#### Scenario: 不以 root 執行
- **WHEN** 在執行中的 api 容器內執行 `id -u`
- **THEN** 輸出不是 `0`

#### Scenario: 根檔案系統唯讀
- **WHEN** 在 api 容器內對 tmpfs 以外的路徑（例：`/server.probe`、`/etc/probe`）寫入
- **THEN** 寫入失敗，錯誤為唯讀檔案系統或權限不足

#### Scenario: tmpfs 可寫入
- **WHEN** 在 api 容器內寫入 `/tmp/probe`
- **THEN** 寫入成功

#### Scenario: capability 與權限提升
- **WHEN** 以 `docker inspect` 查看 api 容器
- **THEN** `CapDrop` 為 `[ALL]`、`CapAdd` 為空，`SecurityOpt` 含 `no-new-privileges:true`，`ReadonlyRootfs` 為 `true`

#### Scenario: 加固後仍正常服務
- **WHEN** 以加固後的設定啟動 api 與 db
- **THEN** api 變成 healthy，`GET /health` 回 `{"status":"ok","database":"up"}`，`GET /api/v1/articles` 回 200

### Requirement: 容器 log 輪替
後端 Staging、Production 與本機 compose 的每個服務（api、db）SHALL 使用 `json-file` log driver，並設定單檔上限 `10m`、最多保留 `3` 個檔案。log 在容器重啟（restart）後 MUST 仍保留；容器被重建（例：部署新映像）時，舊容器的 log 會一併刪除，這是本設定的已知限制。

#### Scenario: log 設定生效
- **WHEN** 以 `docker inspect` 查看 api 或 db 容器的 `HostConfig.LogConfig`
- **THEN** `Type` 為 `json-file`，`Config` 含 `max-size: 10m` 與 `max-file: 3`

#### Scenario: 重啟後 log 仍在
- **WHEN** 對 api 容器執行 `docker restart` 後執行 `docker logs`
- **THEN** 重啟前的 log 仍可看到
