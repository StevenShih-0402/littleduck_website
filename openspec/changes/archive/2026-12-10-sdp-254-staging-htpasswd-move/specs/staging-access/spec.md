## ADDED Requirements

### Requirement: Staging 帳密檔放在秘密專用目錄
兩個 Staging 站台設定 SHALL 從主機的秘密專用目錄 `/opt/mygo-v2-auth` 讀取 Basic Auth 帳密雜湊檔。這個目錄由 mygo 的 Nginx 容器唯讀掛在 `/etc/nginx/auth`，站台設定引用的路徑是 `/etc/nginx/auth/littleduck-staging.htpasswd`。CD 寫入站台設定的目錄 `/opt/edge-sites` MUST NOT 放任何帳密檔。帳密檔的擁有者與權限 MUST 和同目錄下 mygo 的 `staging.htpasswd` 相同，讓 Nginx 讀得到檔案。

#### Scenario: 站台設定引用新路徑
- **WHEN** 渲染 `api-staging`、`web-staging` 兩個站台樣板
- **THEN** 兩份設定的 `auth_basic_user_file` 都是 `/etc/nginx/auth/littleduck-staging.htpasswd`，沒有任何設定引用 `/etc/nginx/edge-sites/` 底下的帳密檔

#### Scenario: 站台設定目錄沒有秘密
- **WHEN** 搬移完成後列出主機 `/opt/edge-sites` 的檔案
- **THEN** 沒有任何 `*.htpasswd` 檔

#### Scenario: 搬移後 Basic Auth 照常運作
- **WHEN** 新設定部署後，以原本的 Staging 帳密請求 `https://staging.stevenshih-littleduck.com/` 與 `https://api.staging.stevenshih-littleduck.com/health`
- **THEN** 兩者都回 2xx；不帶帳密時兩者都回 401
