# audit-log Specification

## Purpose
記錄後台登入嘗試與管理員寫入操作的稽核紀錄，讓事後能追查誰在何時從哪裡做了什麼、結果如何；紀錄與請求日誌分開保存，且不含任何密碼與權杖。

## Requirements

### Requirement: 稽核紀錄的欄位與保存
系統 SHALL 把稽核紀錄寫入獨立的資料表，每筆 MUST 包含：發生時間、操作者、來源 IP、User-Agent、動作、目標、結果、HTTP 狀態碼。結果 MUST 為 `success`（2xx）、`blocked`（429）或 `failure`（其他）之一。來源 IP MUST 取自信任代理設定解析後的用戶端 IP（見 `request-protection`）。稽核紀錄 MUST NOT 包含密碼、JWT、Turnstile token、`Authorization` 標頭或請求內文。User-Agent 超過 512 字元時 MUST 截斷後保存。

#### Scenario: 欄位齊全
- **WHEN** 管理員以有效權杖成功更新一篇文章
- **THEN** 稽核紀錄新增一筆，含操作者（管理員帳號）、IP、User-Agent、時間、動作 `article.update`、目標（文章 id）、結果 `success`、狀態碼 200

#### Scenario: 不記錄機密
- **WHEN** 任何登入嘗試或管理員寫入被記錄
- **THEN** 該筆紀錄的任何欄位都不含請求中的密碼、JWT 或 Turnstile token

### Requirement: 記錄登入嘗試
系統 SHALL 對每一次 `POST /api/v1/auth/login` 記一筆動作為 `auth.login` 的稽核紀錄，不論成功、帳密錯誤、被限流擋下或 Turnstile 驗證失敗。操作者 MUST 為請求中嘗試登入的帳號（超過 64 字元截斷）；請求在讀取帳號前就被擋下時操作者為空字串。

#### Scenario: 登入成功
- **WHEN** 以正確帳密登入
- **THEN** 新增一筆 `auth.login`、結果 `success`、操作者為該帳號的紀錄

#### Scenario: 登入失敗
- **WHEN** 以錯誤密碼登入
- **THEN** 新增一筆 `auth.login`、結果 `failure`、狀態碼 401 的紀錄，紀錄中沒有該密碼

#### Scenario: 登入被封鎖
- **WHEN** 同一 IP 因連續失敗被封鎖後再嘗試登入
- **THEN** 新增一筆 `auth.login`、結果 `blocked`、狀態碼 429 的紀錄

### Requirement: 記錄管理員寫入與刪除
系統 SHALL 對需管理員身分的路由群組中所有非 GET 請求（新增、修改、刪除）記一筆稽核紀錄，包含權杖無效被拒（401）的嘗試。目標為路徑參數（`id` 或 `key`），沒有路徑參數時為空字串。操作者為權杖中的管理員帳號，權杖無效時為空字串。

#### Scenario: 刪除文章
- **WHEN** 管理員刪除文章 `a1`
- **THEN** 新增一筆動作 `article.delete`、目標 `a1`、結果 `success` 的紀錄

#### Scenario: 權杖無效的寫入嘗試
- **WHEN** 以過期權杖呼叫 `PUT /api/v1/settings`
- **THEN** 回應仍為 401，並新增一筆動作 `setting.update`、操作者為空、結果 `failure`、狀態碼 401 的紀錄

#### Scenario: 管理員讀取不記錄
- **WHEN** 管理員呼叫 `GET /api/v1/admin/comments`
- **THEN** 不新增稽核紀錄

### Requirement: 稽核動作命名
管理員寫入的稽核動作 SHALL 依下表命名；不在表內的寫入路由 MUST 以「HTTP method 加路由樣板」為動作名稱照樣記錄。

| 路由 | 動作 |
|------|------|
| `POST /api/v1/articles` | `article.create` |
| `PUT /api/v1/articles/:id` | `article.update` |
| `DELETE /api/v1/articles/:id` | `article.delete` |
| `PUT /api/v1/comments/:id/status` | `comment.status` |
| `PUT /api/v1/comments/:id/reply` | `comment.reply` |
| `PUT /api/v1/settings` | `setting.update` |
| `PUT /api/v1/features/:key` | `feature.update` |

#### Scenario: 切換功能開關
- **WHEN** 管理員把 `turnstile` 開關改為啟用
- **THEN** 新增一筆動作 `feature.update`、目標 `turnstile` 的紀錄

#### Scenario: 未列名的寫入路由
- **WHEN** 日後新增的管理員寫入路由 `POST /api/v1/works` 被呼叫
- **THEN** 新增一筆動作為 `POST /api/v1/works` 的紀錄

### Requirement: 稽核寫入失敗不影響請求
稽核紀錄寫入資料庫失敗時，系統 MUST 只寫錯誤日誌，MUST NOT 改變原請求的回應。

#### Scenario: 稽核表寫入失敗
- **WHEN** 管理員成功更新設定，但稽核紀錄寫入失敗
- **THEN** 回應仍為 200，伺服器日誌有一筆稽核寫入失敗的錯誤
