# 程式碼審查：sdp-215-security-cleanup

## 第 1 輪 — PR 前 — 2026-12-07

- **範圍**：origin/main...HEAD（第 1 輪）
- **已審到**：f2920b0e25afe5afa7a8e55afe7bf7f1f756793e
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：`deploy/**`（刪除 `deploy/drone/`、`deploy/edge/drone.conf.template` 等）、`backend/docker-compose.yml`、`frontend/lib/auth-expiry.mjs`、`frontend/lib/auth-expiry.test.mjs`（PR 中第 7 步再以 `git diff --name-only` 確認）

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | FE | reviewer | 低 | 高 | `frontend/store/lake-context.jsx:113-118`、`frontend/components/admin/admin-shell.jsx:56,66` | tasks 4.2；frontend-data-layer › 後台登入保存與附帶權杖 › 帳密錯誤 | 權杖逾期出現提示後，管理員再輸錯密碼：登入的 401 帶 `expired:false`，handler 不重設 `sessionExpired`，畫面同時顯示「登入已逾期，請重新登入」與「帳密錯誤」。嚴格讀 spec（未帶權杖的 401 MUST NOT 顯示）不符，影響小。修法：`expired:false` 時設回 false，或登入失敗時清掉狀態。 | PR 備註 |
| 2 | FE | reviewer | 中 | 高 | `frontend/lib/auth-expiry.test.mjs`；`frontend/store/lake-context.jsx:107,115,140`、`frontend/lib/api.js:38,51` | frontend-data-layer › 權杖失效、重新登入後提示消失 | 只測純函式 `isSessionExpired`；`api.js` 傳遞 `hadToken`、context 設定／重設 `sessionExpired` 的邏輯沒有測試，寫反也能通過 `npm run test:design`。前端沒有元件／context 測試設施，design.md 已明列為取捨。 | PR 備註 |

- **結果**：通過
