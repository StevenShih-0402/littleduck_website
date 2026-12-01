## ADDED Requirements

### Requirement: 機器人驗證開關
登記表 SHALL 包含 key `turnstile`（名稱「機器人驗證（Turnstile）」，預設**停用**），控制留言板投書、文章留言、贊助視窗與後台登入四處表單是否需要通過 Cloudflare Turnstile（行為見 `bot-verification`）。此開關控制的是表單內的驗證元件，MUST NOT 隱藏表單本身；表單是否顯示仍由各自的開關決定。服務以既有資料庫啟動時 MUST 以停用建立 `turnstile`，其他 key 的狀態不變。`GET /api/v1/features` 的對照表 MUST 含 `turnstile`。

#### Scenario: 既有資料庫補上 turnstile
- **WHEN** 以本變更之前的既有資料庫啟動服務
- **THEN** `turnstile` 以停用建立，`guestbook`、`sponsor` 等既有開關狀態不變

#### Scenario: 公開對照表含 turnstile
- **WHEN** 呼叫 `GET /api/v1/features`
- **THEN** 回應的 `data` 含 `turnstile: false`（預設）

#### Scenario: 停用時表單照常顯示
- **WHEN** `turnstile` 停用、`guestbook` 啟用，一般瀏覽者開啟 `/guest`
- **THEN** 投書表單照常顯示，不含 Turnstile 元件

#### Scenario: 管理員預覽驗證元件
- **WHEN** 管理員在預覽狀態下開啟 `/guest`，`turnstile` 停用、`guestbook` 啟用
- **THEN** 投書表單顯示 Turnstile 元件並帶「停用中・預覽」標示
