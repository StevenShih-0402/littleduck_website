# request-protection Specification

## Purpose
保護公開寫入端點不被濫用：只信任已知反向代理提供的來源 IP，並以來源 IP 對登入、留言、贊助付款建立請求限流，對後台登入加上暴力破解防護。

## Requirements

### Requirement: 只信任設定的反向代理
系統 SHALL 只在直接連線端屬於環境變數 `TRUSTED_PROXIES`（逗號分隔的 IP 或 CIDR）時，才採用 `X-Forwarded-For`／`X-Real-IP` 決定用戶端 IP；未設定時預設信任 `127.0.0.1/8`、`::1/128`、`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`。直接連線端不在信任清單時，用戶端 IP MUST 為直接連線端位址。`TRUSTED_PROXIES` 含無法解析的項目時，服務 MUST 在啟動階段 fail-fast 並輸出明確錯誤。限流、登入防護與稽核紀錄 MUST 使用此用戶端 IP。

#### Scenario: 非信任來源偽造 X-Forwarded-For
- **WHEN** 直接連線端不在信任清單，請求帶 `X-Forwarded-For: 1.2.3.4`
- **THEN** 系統採用直接連線端位址作為用戶端 IP，不採用 `1.2.3.4`

#### Scenario: 經信任代理轉送
- **WHEN** 直接連線端為信任代理，`X-Forwarded-For` 最右側的非信任位址為 `203.0.113.7`
- **THEN** 系統以 `203.0.113.7` 作為用戶端 IP

#### Scenario: 設定值無法解析
- **WHEN** `TRUSTED_PROXIES` 設為 `not-an-ip` 後啟動
- **THEN** 服務於啟動階段輸出錯誤並終止

### Requirement: 公開寫入端點限流
系統 SHALL 依用戶端 IP 對下列端點限流，計數保存在服務記憶體內（重啟後歸零）：

| 端點 | 上限 |
|------|------|
| `POST /api/v1/auth/login` | 每 1 分鐘 10 次 |
| `POST /api/v1/comments` | 每 10 分鐘 5 次 |
| `POST /api/v1/payments` | 每 10 分鐘 10 次 |

超過上限的請求 MUST 回傳 429、錯誤碼 `RATE_LIMITED` 的統一錯誤格式，並帶 `Retry-After` 標頭（秒數），且 MUST NOT 執行該操作。不同端點的計數互不影響，不同 IP 的計數互不影響。帶有效管理員權杖的請求同樣受限。

#### Scenario: 留言超過上限
- **WHEN** 同一 IP 在 10 分鐘內第 6 次呼叫 `POST /api/v1/comments`
- **THEN** 回傳 429、錯誤碼 `RATE_LIMITED`、帶 `Retry-After`，且不建立留言

#### Scenario: 不同 IP 各自計數
- **WHEN** IP A 已達留言上限，IP B 首次張貼留言
- **THEN** IP B 的請求正常處理

#### Scenario: 視窗過後恢復
- **WHEN** 同一 IP 達上限後等待超過該端點的時間視窗
- **THEN** 下一次請求正常處理

### Requirement: 後台登入暴力破解防護
系統 SHALL 依用戶端 IP 記錄登入失敗（帳密錯誤的 401）。同一 IP 自第一次失敗起 15 分鐘內累積 5 次失敗時，MUST 封鎖該 IP 的登入 15 分鐘：封鎖期間的登入請求一律回 429、錯誤碼 `RATE_LIMITED`、帶 `Retry-After`，且 MUST NOT 比對帳密。登入成功 MUST 清除該 IP 的失敗計數。Turnstile 驗證失敗、格式錯誤（400）不計入失敗次數。

#### Scenario: 連續失敗後封鎖
- **WHEN** 同一 IP 連續 5 次以錯誤密碼登入後，第 6 次以正確帳密登入
- **THEN** 第 6 次回傳 429、錯誤碼 `RATE_LIMITED`，不簽發權杖

#### Scenario: 成功登入清除計數
- **WHEN** 同一 IP 失敗 4 次後登入成功，再失敗 4 次
- **THEN** 這些請求都不被封鎖（失敗回 401、成功回 200）

#### Scenario: 封鎖期滿解除
- **WHEN** 被封鎖的 IP 在封鎖開始 15 分鐘後以正確帳密登入
- **THEN** 回傳 200 與權杖
