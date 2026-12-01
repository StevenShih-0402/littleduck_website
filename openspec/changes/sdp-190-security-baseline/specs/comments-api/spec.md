## ADDED Requirements

### Requirement: 留言名稱與內容長度上限
留言張貼端點 SHALL 先去除名稱與內容的頭尾空白，再檢查：名稱與內容不可為空、名稱不超過 20 字、內容不超過 300 字（以 Unicode 字元計，中英文都算一字）。不符時 MUST 回傳 400 與統一錯誤格式（錯誤碼 `BAD_REQUEST`，訊息指出是哪個欄位超過上限），不建立留言。建立的留言 MUST 保存去除頭尾空白後的值。此上限與前台輸入框的 `maxLength` 一致，管理員預覽同樣適用。

#### Scenario: 名稱超過上限
- **WHEN** 以 21 個字的名稱張貼留言
- **THEN** 回傳 400、錯誤碼 `BAD_REQUEST`，不建立留言

#### Scenario: 內容超過上限
- **WHEN** 以 301 個中文字的內容張貼留言
- **THEN** 回傳 400、錯誤碼 `BAD_REQUEST`，不建立留言

#### Scenario: 剛好在上限
- **WHEN** 以 20 字名稱與 300 字內容張貼留言
- **THEN** 回傳 201 並建立 pending 留言

#### Scenario: 只有空白
- **WHEN** 以只含空白的內容張貼留言
- **THEN** 回傳 400、錯誤碼 `BAD_REQUEST`，不建立留言
