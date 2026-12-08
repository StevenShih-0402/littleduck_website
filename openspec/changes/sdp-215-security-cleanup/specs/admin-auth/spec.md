## MODIFIED Requirements

### Requirement: 管理員以帳密登入並取得權杖
系統 SHALL 提供 `POST /api/v1/auth/login`，接受管理員帳號與密碼，與環境變數設定的單一管理員憑證比對；比對成功回傳有效期限內的 JWT 存取權杖，失敗回傳 401 與統一錯誤格式。管理員憑證與 JWT 秘鑰 MUST 來自環境變數，MUST NOT 寫死於程式碼。權杖效期由 `JWT_TTL` 決定；版控中的範本與本機 compose 預設值 MUST 為 2 小時。`GIN_MODE=release` 且 `JWT_TTL` 超過 12 小時時，系統 SHALL 於啟動時寫一筆 warn 日誌（不阻止啟動）。

#### Scenario: 帳密正確登入成功
- **WHEN** 以符合環境變數設定的管理員帳號與密碼呼叫 `POST /api/v1/auth/login`
- **THEN** 回傳 200 與一組 JWT 權杖（含過期時間），過期時間為簽發時間加上 `JWT_TTL`

#### Scenario: 密碼錯誤登入失敗
- **WHEN** 以錯誤密碼呼叫 `POST /api/v1/auth/login`
- **THEN** 回傳 401 與統一錯誤格式，且不簽發權杖

#### Scenario: 缺少管理員憑證設定
- **WHEN** 伺服器啟動時未設定管理員帳密或 JWT 秘鑰等必要環境變數
- **THEN** 系統於啟動階段 fail-fast 並輸出明確錯誤，不進入服務狀態

#### Scenario: release 模式效期過長
- **WHEN** 以 `GIN_MODE=release`、`JWT_TTL=24h` 啟動
- **THEN** 服務正常啟動，並寫一筆 warn 日誌指出 `JWT_TTL` 超過 12 小時

#### Scenario: 效期在建議範圍內
- **WHEN** 以 `GIN_MODE=release`、`JWT_TTL=2h` 啟動
- **THEN** 不寫效期相關的 warn 日誌

## ADDED Requirements

### Requirement: 秘鑰輪替後既有權杖失效
更換 `JWT_SECRET` 並重啟服務後，以舊秘鑰簽發的權杖 MUST 一律被拒（401），管理員要重新登入。輪替程序 SHALL 寫在部署 runbook。

#### Scenario: 以舊秘鑰簽發的權杖
- **WHEN** 服務以新的 `JWT_SECRET` 啟動後，帶以舊秘鑰簽發、尚未到期的權杖呼叫受保護端點
- **THEN** 回傳 401 與統一錯誤格式，且不執行該操作
