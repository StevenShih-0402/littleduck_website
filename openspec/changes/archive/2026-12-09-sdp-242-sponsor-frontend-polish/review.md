# 程式碼審查：sdp-242-sponsor-frontend-polish

## 第 1 輪 — PR 前 — 2026-12-09

- **範圍**：origin/main...HEAD（第 1 輪）
- **已審到**：a74f61635532e5a0b8b84205bf8b8c4b9a2f67c2
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：無

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| — | — | reviewer | — | — | — | — | 無發現（delta spec 兩份的需求、tasks 1.1～4.1 皆對應到改動與測試） | — |

- **結果**：通過

## 第 2 輪 — PR 中 — 2026-12-09

- **範圍**：origin/main...HEAD（PR 中第 1 輪）
- **已審到**：a75e00f2846795d1bead9e1ec794b801c72067ee（收尾 HEAD）
- **審查指令**：
  - PR 中：CI 全綠（ci/woodpecker/pr/ci-backend、ci/woodpecker/pr/ci-frontend）；`/code-review medium /home/steven/side_projects/littleduck_website/wt/sdp-242-sponsor-frontend-polish origin/main...HEAD`；/security-review 不適用（非高風險）；reviewer 評定模式（已派）
- **高風險檔案**：無
- **風險等級**：中 — 動到 backend/、frontend/ 執行期程式碼，非破壞性 API 變更，未命中高風險檔案樣式

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | /code-review | — | — | backend/internal/service/setting_service.go:56 | site-settings-api › 贊助檔位金額驗證 | 既有超界檔位會讓任何設定更新（含只改標題）回 400 | 不成立：proposal「相容性注意」與 design「Risks / Trade-offs」已明確接受，錯誤訊息指出第幾個檔位 |
| 2 | FE | /code-review | 低 | 中 | frontend/lib/api-error.mjs:24；frontend/lib/api.js:62-63 | payment-integration › 前台贊助付款流程 | `isNotFoundError` 只看 status 404，沒有 envelope 的 404（代理或 Gin 預設 404）也會被當成查無交易而顯示「付款未完成」；可加 `err.code === "NOT_FOUND"` | PR 備註 |
| 3 | FE | /code-review | — | — | frontend/components/front/sponsor-result-page.jsx:276 | payment-integration › 前台贊助付款流程 | 單次 404 即停止輪詢，暫時讀不到紀錄時會誤判 | 不成立：付款紀錄在 CreatePayment 同步寫入後才導向綠界，無讀取副本，只有 ErrRecordNotFound 轉 404 |
| 4 | FE | /code-review | — | — | frontend/components/front/sponsor-fab.jsx:74 | payment-integration › 從付款頁按上一頁返回 | 隱藏的綠界表單不會移除 | 不成立：design D3 明確接受，舊表單不會再被送出 |
| 5 | FE | /code-review | — | — | frontend/components/admin/admin-sponsor.jsx:148 | payment-integration › 後台本月統計 | 頁面停留跨月時「本月」不更新 | 不成立：design D4 明確接受（重新整理即更新） |
| 6 | FE | /code-review | — | — | frontend/components/admin/admin-sponsor.jsx:57、:96 | 無 | tiers 為 null 時無法儲存／渲染當掉 | 不成立：既有問題（main 上 `sp.tiers.map` 已如此），非本次引入 |

- **結果**：通過
