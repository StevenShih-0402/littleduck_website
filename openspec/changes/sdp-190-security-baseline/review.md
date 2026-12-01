# 程式碼審查：sdp-190-security-baseline

## 第 1 輪 — PR 前 — 2026-12-01 10:28

- **範圍**：origin/main...HEAD
- **已審到**：cf2707b1be8a054dd73ce24d4c17fc34655606b8
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：backend/internal/middleware/**、backend/internal/model/**、backend/internal/controller/auth_controller.go、backend/internal/controller/payment_controller.go

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | FE | reviewer | 中 | 高 | frontend/components/turnstile-widget.jsx:16-20,88；guest-page.jsx:20,54；article-page.jsx:108,164；sponsor-fab.jsx:39,111 | design Goals「Turnstile 預設停用，不擋任何表單」；bot-verification › 前台表單嵌入 Turnstile | 合併後的預設狀態（turnstile 停用、前端沒設 TURNSTILE_SITE_KEY）下，管理員在同一分頁登入時 gateMode 為 preview，useTurnstileRequired() 回 true → 留言板、文章留言、贊助都顯示「機器人驗證未設定」、送出按鈕一直停用，SDP-149 的管理員預覽無法送出；設了 site key 但沒設 secret 時，管理員每次送出都拿到 503。spec 字面要求與 design Goal 互相矛盾 | PR 備註 |
| 2 | BE | reviewer | 低 | 高 | backend/internal/middleware/login_guard.go:58-90 | request-protection › 後台登入暴力破解防護 | 封鎖檢查（c.Next() 前）與累計失敗（c.Next() 後）分在兩段鎖裡；同一 IP 平行送錯誤密碼時，已通過檢查的請求不受第 5 次失敗後的封鎖影響 → 每輪封鎖前最多可試 10 組（受限流兜底） | PR 備註 |
| 3 | FE | reviewer | 中 | 高 | frontend/components/turnstile-widget.jsx、frontend/proxy.js、四個表單的送出停用與重設邏輯 | bot-verification 各 Scenario；security-headers › 前台網頁的安全標頭 | 元件顯示判斷、沒有 token 時停用、送出後重設、proxy 加 CSP 都沒有自動化測試，只有純函式有測試；#1 這類邏輯錯誤靠 lint／typecheck 抓不到 | PR 備註 |

- **結果**：通過

## 第 2 輪 — PR 中 — 2026-12-01 10:47

- **範圍**：origin/main...HEAD
- **已審到**：70a3b6fb8815bdc78a119edcc5e3b0680b4f0ca3（收尾 HEAD）
- **審查指令**：
  - PR 中：CI 全綠（ci/woodpecker/pr/ci-backend、ci/woodpecker/pr/ci-frontend）；`/code-review high /home/steven/side_projects/littleduck_website/wt/sdp-190-security-baseline origin/main...HEAD`；/security-review 已跑（無可信度達門檻的弱點，3 條加固建議）；reviewer 評定模式（已派）
- **高風險檔案**：backend/internal/middleware/**、backend/internal/model/**、backend/internal/controller/auth_controller.go、backend/internal/controller/payment_controller.go
- **風險等級**：高 — 命中高風險檔案樣式（middleware、model、auth、payment）；非破壞性 API 變更；/security-review 無成立的弱點

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | FE | /code-review | — | — | frontend/components/turnstile-widget.jsx:16-20 | — | 預設狀態下管理員預覽時 useTurnstileRequired 回 true，送出鈕一直停用 | 不成立：第 1 輪 #1 重複 |
| 2 | BE | /code-review | 中 | 高 | backend/internal/router/router.go:140,164；backend/internal/middleware/audit.go:44-75 | audit-log › 記錄管理員寫入與刪除、記錄登入嘗試 | 未認證者不斷送管理員路由的非 GET 請求（或登入超過限流）→ 每次都寫入一筆 audit_logs（UA 最長 512 字元），管理員路由沒有限流，資料表與磁碟無上限成長。這是規格要求的行為，要修須同時改規格（管理員非 GET 加限流或抽樣寫入），建議另開 issue | PR 備註 |
| 3 | BE | /code-review | — | — | backend/internal/middleware/login_guard.go:58-90 | — | 平行登入請求每輪封鎖可試 10 組 | 不成立：第 1 輪 #2 重複 |
| 4 | FE | /code-review | 低 | 高 | frontend/components/front/article-page.jsx:110-122,167；frontend/components/front/guest-page.jsx:27-39,57 | bot-verification › 前台表單嵌入 Turnstile | 沒有送出中的防護：turnstile 啟用時連點兩下，用同一個單次 token 送兩次 → 第二次 403 TURNSTILE_FAILED，留言已送出卻顯示失敗 | PR 備註 |
| 5 | FE | /code-review | 低 | 高 | frontend/components/front/sponsor-fab.jsx:36,80,108；frontend/components/front/article-page.jsx:105,138,164 | bot-verification › 前台表單嵌入 Turnstile | 關閉贊助視窗或收合留言區時元件卸載，但沒清除 tsToken → 重新打開時送出鈕立刻可按，舊 token 過期會拿到 403 | PR 備註 |
| 6 | BE | /code-review | 低 | 中 | backend/internal/router/router.go:78-80；docs/deployment-runbook.md:115-119,189 | design Risks；proposal「部署前置」 | 只寫 warn 是 design 決定（不成立部分）；runbook 的重點欄位清單沒列必設的 CORS_ALLOWED_ORIGINS，前端 .env 段也沒提選填的 TURNSTILE_SITE_KEY（文件缺口） | PR 備註 |
| 7 | FE | /code-review | 低 | 高 | frontend/components/turnstile-widget.jsx:18；frontend/components/admin/admin-shell.jsx:28-32 | bot-verification › 後台登入嵌入 Turnstile | 開關載入完成前 useTurnstileRequired 回 false → turnstile 啟用時可不帶 token 送出登入，拿到 403；/features 讀取失敗時元件不顯示但後端開關啟用，管理員會一直 403（復原 SQL 見 design Risks） | PR 備註 |
| 8 | BE | /security-review | 低 | 中 | backend/internal/service/turnstile/ | design D4 | siteverify 未檢查 hostname/action（加固建議，design D4 已決定由 widget 後台限制主機） | PR 備註 |
| 9 | BE | /security-review | 低 | 中 | backend/internal/config/config.go | request-protection › 信任代理；design D1 | 預設 TRUSTED_PROXIES 含私有網段；prod／staging compose 不對外開埠，只有後端埠直接對外時才有影響（加固建議） | PR 備註 |
| 10 | FE | /security-review | 低 | 中 | frontend/lib/security-headers.mjs | design D6；proposal「不做」 | CSP script-src 保留 'unsafe-inline'，已知取捨，以 nonce 收緊另開 issue（加固建議） | PR 備註 |

- **結果**：通過

## 第 3 輪 — PR 前 — 2026-12-01 11:35

- **範圍**：70a3b6fb8815bdc78a119edcc5e3b0680b4f0ca3..HEAD（前端退回第 1、2 次的修正）
- **已審到**：9f2dab633bf1c8e64da9d36ed491d29629cb95bb
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：本輪增量無（只動 frontend/lib、frontend/components/turnstile-widget.jsx 與變更目錄）

第 1 輪 #1（管理員預覽時送出鈕停用）已由 turnstileBlocksSubmit 修正解決。

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | FE | reviewer | 中 | 高 | frontend/lib/turnstile.mjs:39-41；frontend/components/turnstile-widget.jsx:16-20,63-64；backend/README.md:90；design.md Risks | design Risks「啟用前先以管理員預覽試送一次」；bot-verification › 停用時管理員預覽不擋送出 | 預覽時沒有 token 也能送出，後端在開關停用時對不帶 token 的請求直接放行、不呼叫 siteverify。管理員依 README 在 Staging 預覽試送時，若 site key 設錯（元件 error、token 為 null）或在取得 token 前就按送出 → 回 201，誤以為金鑰正確 → 啟用開關後登入頁拿不到 token、管理員登不進後台，只能用 SQL 復原。建議：預覽且沒有 token 時在元件旁提示「本次送出不會驗證金鑰」，或在 README:90 補上「須等元件顯示驗證通過後再送出」 | PR 備註 |

- **結果**：通過

## 第 4 輪 — PR 中 — 2026-12-01 11:48

- **範圍**：70a3b6fb8815bdc78a119edcc5e3b0680b4f0ca3..HEAD
- **已審到**：328204c8cedf8037a7f87288df596e9e0a41b834（收尾 HEAD）
- **審查指令**：
  - PR 中：CI 全綠（ci/woodpecker/pr/ci-backend、ci/woodpecker/pr/ci-frontend，pipeline 17）；`/code-review high /home/steven/side_projects/littleduck_website/wt/sdp-190-security-baseline 70a3b6fb8815bdc78a119edcc5e3b0680b4f0ca3..HEAD`；/security-review 已跑（無高信心弱點，2 條加固建議皆為舊發現）；reviewer 評定模式（已派）
- **高風險檔案**：本輪增量無；整個變更命中 backend/internal/middleware/**、backend/internal/model/**、backend/internal/controller/auth_controller.go、backend/internal/controller/payment_controller.go
- **風險等級**：高 — 命中高風險檔案樣式（middleware、model、auth、payment）；非破壞性 API 變更；/security-review 無成立的弱點
- **更正**：第 3 輪 #1 的檔案:行號 `frontend/lib/turnstile.mjs:39-41` 應為 `frontend/lib/turnstile.mjs:25-27`（原值是 patch hunk 行號）

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | FE | /code-review | — | — | frontend/components/turnstile-widget.jsx:19；frontend/lib/turnstile.mjs:25-27 | — | 預覽時沒有 token 也能送出，預覽試送成功不代表金鑰正確 | 不成立：第 3 輪 #1 重複 |
| 2 | FE | /code-review | — | — | frontend/components/turnstile-widget.jsx:18 | — | 開關載入前不擋送出；/features 讀取失敗時元件不顯示 | 不成立：第 2 輪 #7 重複 |
| 3 | FE | /code-review | — | — | frontend/components/turnstile-widget.jsx:67-74 | — | 元件卸載時沒清 token | 不成立：第 2 輪 #5 重複 |
| 4 | FE | /code-review | 低 | 高 | openspec/changes/sdp-190-security-baseline/design.md:224,226 | tasks 7.6；bot-verification › 停用時管理員預覽不擋送出 | design.md:226 仍寫「結果不是 hide 且沒有 token 時停用按鈕」，與修正後只在 show 時擋的程式碼及 delta spec 矛盾；:224 列純函式時漏了 turnstileBlocksSubmit（文件不一致，不影響行為） | PR 備註 |
| 5 | — | /code-review | 低 | 高 | openspec/changes/sdp-190-security-baseline/review.md（第 3 輪 #1） | 無 | 第 3 輪 #1 行號寫錯 | PR 備註（已於本輪「更正」欄更正） |
| 6 | BE | /security-review | — | — | backend/internal/config/config.go | — | Production 把 TRUSTED_PROXIES 設為實際反向代理位址 | 不成立：第 2 輪 #9 重複 |
| 7 | BE | /security-review | — | — | backend/internal/service/turnstile/ | — | siteverify 加查 hostname／action | 不成立：第 2 輪 #8 重複 |

- **結果**：通過
