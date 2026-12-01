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
