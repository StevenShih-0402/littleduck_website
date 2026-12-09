## Why

Staging 的 Basic Auth 帳密雜湊檔目前放在共用主機的 `/opt/edge-sites/littleduck-staging.htpasswd`（`root:root 644`），也就是 CD 寫入站台設定的目錄。SDP-249 拆分部署帳號後，`/opt/edge-sites` 會對其他帳號保留唯讀，SDP-249 的設計規定這個目錄不放秘密。這個檔要先搬走，SDP-249 才能建立帳號（SDP-254）。

## What Changes

- `deploy/edge/api-staging.conf.template`、`deploy/edge/web-staging.conf.template`：`auth_basic_user_file` 從 `/etc/nginx/edge-sites/littleduck-staging.htpasswd` 改成 `/etc/nginx/auth/littleduck-staging.htpasswd`。mygo 的 Nginx 容器已把主機 `/opt/mygo-v2-auth` 唯讀掛在 `/etc/nginx/auth`，mygo 自己的 `staging.htpasswd` 也在那裡。
- `deploy/edge/install-sites.sh`：只改開頭註解的帳密檔範例路徑。帳密檔檢查本來就從 conf 抓 `auth_basic_user_file` 的路徑，在容器內檢查，邏輯不用改。
- `deploy/edge/test-install-sites.sh`、`deploy/edge/test-staging-auth.sh`：假 Nginx 容器把帳密檔放在 `/etc/nginx/auth/`，不再放在站台目錄，讓測試跟新的主機配置一致。
- `docs/deployment-runbook.md`、`docs/cicd.md`：帳密檔位置、建立與輪替步驟（改由 root 執行，擁有者與權限比照 mygo 的 `staging.htpasswd`），以及前置條件（Nginx 要掛載 `/opt/mygo-v2-auth`）。
- 主機搬檔（`[OPS]` 任務，由 user 以 root 執行）：合併前先複製檔案，合併後 CD 部署新設定，驗證兩個 Staging 站台的 Basic Auth 正常，最後才刪舊檔。中間保留一段新舊路徑並存的期間。
- 非破壞性變更：沒有 API 變更、沒有 `backend/` Go 程式碼、沒有 `frontend/` 變更。Staging 帳密不變，Production 不受影響。

## Capabilities

### New Capabilities
（無）

### Modified Capabilities
- `staging-access`：新增需求，規定 Staging 帳密檔放在秘密專用的掛載目錄，不放在站台設定目錄。
- `edge-sites`：「安裝站台前在 Nginx 容器內檢查帳密檔」的「帳密檔存在」情境，原本寫「帳密檔放在主機站台目錄」，改成「放在主機秘密目錄」。

## Impact

- **預計修改的檔案範圍**（判斷能否與其他 issue 並行時用）：
  - `deploy/edge/api-staging.conf.template`（修改）
  - `deploy/edge/web-staging.conf.template`（修改）
  - `deploy/edge/install-sites.sh`（修改：只改註解）
  - `deploy/edge/test-install-sites.sh`（修改）
  - `deploy/edge/test-staging-auth.sh`（修改）
  - `docs/deployment-runbook.md`（修改：第 0 節前置條件、第 7 節 Staging 身分驗證）
  - `docs/cicd.md`（修改：「Staging 身分驗證（SDP-181）」一節）
  - 不改 `backend/`、`frontend/`、`.woodpecker/`、`deploy/ci/`、Production 樣板（`api.conf.template`、`web.conf.template`、`woodpecker.conf.template`）。
- **風險**：命中高風險檔案樣式 `deploy/**`，整個變更判定為**高風險**，PR 要等 user 回覆「合併」。
- **相依（主機現況）**：mygo-v2 的 Nginx 容器把 `/opt/mygo-v2-auth` 唯讀掛在 `/etc/nginx/auth`（issue 的描述，`[OPS:pre]` 任務會在主機上確認）。`/opt/mygo-v2-auth` 目前是 `root:root 755`。
- **部署順序**：推到 `main` 會自動執行 `cd-backend-staging`、`cd-frontend-staging`，渲染並安裝新設定。所以**複製檔案（`[OPS:pre]`）必須在合併前完成**，否則 `install-sites.sh` 會以「帳密檔 … 不存在」中止部署。
- **API**：無變更（`openapi.yaml` 為 `paths: {}`）。
