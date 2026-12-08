## MODIFIED Requirements

### Requirement: docker-compose 本機環境
專案 SHALL 提供 docker-compose 定義 api 與 PostgreSQL 服務：資料庫資料 MUST 以 volume 持久化，api 服務由 compose 注入環境變數。管理員密碼 `ADMIN_PASSWORD` MUST NOT 有預設值，必須由環境變數或 `backend/.env` 提供；未提供時 `docker compose` MUST 在建立容器前失敗，並在錯誤訊息指出缺少 `ADMIN_PASSWORD` 與提供方式。

#### Scenario: 一鍵啟動完整環境
- **WHEN** 已提供 `ADMIN_PASSWORD` 後執行 `docker compose up`
- **THEN** PostgreSQL 與 api 服務啟動，api 完成 DB 連線與 AutoMigrate 並可服務請求

#### Scenario: 未提供管理員密碼
- **WHEN** 環境變數與 `backend/.env` 都沒有 `ADMIN_PASSWORD` 時執行 `docker compose up`
- **THEN** 指令失敗、不建立任何容器，錯誤訊息含 `ADMIN_PASSWORD` 與提供方式

#### Scenario: 資料持久化
- **WHEN** `docker compose down` 後再次 `up`（未刪 volume）
- **THEN** 資料庫既有資料仍存在
