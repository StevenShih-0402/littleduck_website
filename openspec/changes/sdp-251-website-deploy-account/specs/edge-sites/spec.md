## MODIFIED Requirements

### Requirement: 安裝站台前在 Nginx 容器內檢查憑證
站台安裝腳本 SHALL 在放入任何站台設定之前，對每個 `littleduck-*.conf` 引用的 `/etc/letsencrypt/live/...` 檔案，在 mygo-v2 的 Nginx 容器內確認檔案存在。檢查 MUST NOT 依賴執行帳號（CD 的部署帳號 `website-deploy`）對主機 `/etc/letsencrypt/live`、`/etc/letsencrypt/archive` 的讀取或進入權限。

#### Scenario: 憑證存在且主機憑證目錄為 700
- **WHEN** 主機 `/etc/letsencrypt/live`、`/etc/letsencrypt/archive` 為 root 專屬的 700，站台引用的憑證已核發且掛進 Nginx 容器，以 `website-deploy` 執行安裝腳本
- **THEN** 憑證檢查通過，站台設定放入站台目錄，`nginx -t` 通過後 reload，輸出「站台設定已更新並 reload」，結束碼為 0

#### Scenario: 憑證不存在
- **WHEN** 站台設定引用的憑證在 Nginx 容器內不存在
- **THEN** 腳本輸出 `<conf 檔名>：憑證 <路徑> 不存在，請先依 runbook 核發` 到 stderr，以非 0 結束碼中止，站台目錄內容與執行前相同，Nginx 不 reload

#### Scenario: 無法在容器內執行檢查
- **WHEN** 對 Nginx 容器執行檢查指令本身失敗（例：容器在檢查途中停止）
- **THEN** 腳本以有別於「憑證不存在」的錯誤訊息中止，結束碼非 0，站台目錄內容與執行前相同
