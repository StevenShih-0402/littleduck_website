## MODIFIED Requirements

### Requirement: Staging 帳密不進版控
Staging 的 Basic Auth 帳密 SHALL 只以雜湊檔存在主機上、以明文只存在 CI（Woodpecker）的 secret；版控中的站台設定與腳本 MUST NOT 含帳密或通行 cookie 的實際值。

#### Scenario: 檢查版控
- **WHEN** 在 repo 搜尋 Staging 帳密或通行 cookie 值
- **THEN** 找不到；站台樣板只含變數佔位與帳密檔路徑
