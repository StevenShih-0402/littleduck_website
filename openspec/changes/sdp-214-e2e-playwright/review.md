# 程式碼審查：sdp-214-e2e-playwright

## 第 1 輪 — PR 前 — 2026-12-06 23:50

- **範圍**：origin/main...HEAD
- **已審到**：84ccc63746dacdce743c8a07b2e1e010622d3a31
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：backend/docker-compose.e2e.yml（命中 `backend/docker-compose*.yml`）

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | FE | reviewer | 中 | 高 | frontend/e2e/comments.spec.mjs:352-357 | 留言 e2e › 開關停用；tasks 3.2 | 「開關停用：訪客看不到留言表單」在 page.goto 後直接 toHaveCount(0)，沒等 /api/v1/features 回應；FeatureGate 載入前回 null，所以 guestbook 閘門壞掉也會通過。文章頁組的 `s.open(page).catch(() => {})` 吞掉展開失敗。Requirement「已公開的留言照常顯示」無對應斷言。建議：斷言前等開關載入、拿掉 .catch、補已公開留言仍可見的斷言 | PR 備註 |
| 2 | FE | reviewer | 中 | 高 | frontend/e2e/comments.spec.mjs:433 | 管理員預覽不因缺 token 停用送出 › 驗證元件區塊標示「停用中・預覽」；tasks 3.2 | `getByText('停用中・預覽').first()` 會被贊助浮動按鈕（sponsor_payment 預設停用）的預覽小標滿足，無法證明 Turnstile 區塊有預覽標示。建議把定位限縮在投書表單內 | PR 備註 |

- **結果**：通過
