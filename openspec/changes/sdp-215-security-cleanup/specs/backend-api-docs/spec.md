## MODIFIED Requirements

### Requirement: Swagger 文件自動產生
系統 SHALL 以 swaggo 註解描述 API 端點並產生 OpenAPI 文件；所有對外 API 端點 MUST 具備 swag 註解（摘要、參數、回應格式）。Swagger UI 透過 `/swagger/*any` 提供，是否掛載由選填環境變數 `SWAGGER_ENABLED` 決定：設為 `true` 時掛載、設為 `false` 時不掛載；未設定時，`GIN_MODE=release` MUST NOT 掛載，其他模式掛載。不掛載時 `/swagger/` 底下所有路徑 MUST 回 404。`SWAGGER_ENABLED` 不是 `true`、`false` 或空值時，系統 MUST 於啟動階段 fail-fast。

#### Scenario: Swagger UI 可瀏覽
- **WHEN** 以 `GIN_MODE=debug` 且未設定 `SWAGGER_ENABLED` 啟動後開啟 `/swagger/index.html`
- **THEN** 顯示 Swagger UI，列出 health 與各模組端點

#### Scenario: release 模式預設不公開
- **WHEN** 以 `GIN_MODE=release` 且未設定 `SWAGGER_ENABLED` 啟動後請求 `/swagger/index.html` 或 `/swagger/doc.json`
- **THEN** 回 404，其他 API 端點不受影響

#### Scenario: 明確開啟
- **WHEN** 以 `GIN_MODE=release` 且 `SWAGGER_ENABLED=true` 啟動後開啟 `/swagger/index.html`
- **THEN** 顯示 Swagger UI

#### Scenario: 明確關閉
- **WHEN** 以 `GIN_MODE=debug` 且 `SWAGGER_ENABLED=false` 啟動後請求 `/swagger/index.html`
- **THEN** 回 404

#### Scenario: 設定值無效
- **WHEN** `SWAGGER_ENABLED=yes` 時啟動
- **THEN** 啟動失敗，錯誤訊息指出 `SWAGGER_ENABLED` 只接受 `true` 或 `false`

#### Scenario: 文件可重新產生
- **WHEN** 執行 `make swag`（或 `swag init`）
- **THEN** `docs/` 目錄依最新註解重新產生且編譯通過
