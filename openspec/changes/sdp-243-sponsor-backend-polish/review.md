# 程式碼審查：sdp-243-sponsor-backend-polish

## 第 1 輪 — PR 前 — 2026-12-09

- **範圍**：origin/main...HEAD（第 1 輪）
- **已審到**：68296ff4052db2c7b068ca31dc174c27a37abce4
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：`backend/internal/model/donation.go`（model/**）、`backend/internal/service/payment/**`、`backend/internal/controller/payment_controller.go`

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | reviewer | 中 | 高 | `backend/internal/service/payment_expiry_test.go`（`TestPaymentExpirer_MockRepoOnlyExpiresOldPending`）；`backend/internal/repository/donation_repository.go`（`ExpirePendingBefore`） | 待付款逾時 › 已付款或失敗的舊紀錄；tasks 1.2 | 「只改 pending、不動 paid/failed」由 repository 的 SQL 條件決定，但只有 mock 被測；執行驗證觀察點 4～7 也沒有放 25 小時前的 paid/failed。實作讀起來正確，屬漏測。建議日後在觀察點多插舊 paid/failed 確認不變，或建立 repository 測試基礎設施。 | PR 備註 |
| 2 | BE | reviewer | 低 | 高 | 無對應測試 | 待付款逾時 › 逾時不影響統計；後台贊助紀錄清單 › 逾時紀錄仍列出 | 行為靠既有程式（`FindAll` 不過濾、前端統計只計 paid），應正確，但本次沒有測試或觀察點對到 `/donations`。 | PR 備註 |

- **結果**：通過
