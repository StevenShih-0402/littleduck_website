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

## 第 2 輪 — PR 中 — 2026-12-09

- **範圍**：origin/main...HEAD（PR 中第 1 輪）
- **已審到**：fa4ac2559edc37e53cad4b269d588857c3ff2007（收尾 HEAD）
- **審查指令**：
  - PR 中：CI 全綠（ci/woodpecker/pr/ci-backend、ci/woodpecker/pr/ci-frontend）；`/code-review high /home/steven/side_projects/littleduck_website/wt/sdp-243-sponsor-backend-polish origin/main...HEAD`；/security-review 已跑（無 HIGH／MEDIUM 發現）；reviewer 評定模式（已派）
- **高風險檔案**：`backend/internal/model/donation.go`、`backend/internal/service/payment/ecpay.go`、`backend/internal/service/payment/ecpay_test.go`、`backend/internal/service/payment/payment.go`、`backend/internal/controller/payment_controller.go`
- **風險等級**：高 — 命中高風險檔案樣式（資料表結構 model/**、金流 service/payment/** 與 payment_controller.go）；無破壞性 API 變更；/security-review 無成立發現

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | FE | /code-review | 低 | 高 | `frontend/components/admin/admin-sponsor.jsx:18`、`frontend/lib/sponsor.mjs:25-27`、`frontend/components/front/sponsor-result-page.jsx:38` | 後台贊助紀錄清單 › 逾時紀錄仍列出 | 前端未處理 `expired`：後台顯示原始英文；結果頁把 expired 歸為 missing 並停止輪詢（實際影響極小，重新整理可見 paid）。本次範圍明定不改前端。 | PR 備註（另開前端 issue 補「已逾時」標籤與結果頁顯示） |
| 2 | BE | /code-review | — | — | `backend/internal/service/payment_service.go:47` | 綠界付款結果通知 › 驗章設定缺漏 | 公開 callback 回 `0\|ECPay Config Missing` 揭露缺設定。 | 不成立：spec 與 issue 完成條件明定此回應字串；缺設定時通知一律被拒，無可利用路徑 |
| 3 | BE | /code-review | 低 | 中 | `backend/internal/service/payment/payment.go:44-46` | 綠界付款結果通知 › 驗章設定缺漏 | 空金鑰拒絕的責任移到 provider 的 `VerifyCallback`；目前唯一實作有檢查且有測試，風險只在未來 provider。 | PR 備註（介面註解可改為 MUST 回 ErrNotConfigured） |
| 4 | BE | /code-review | 低 | 高 | `backend/cmd/server/main.go:57-58` | 無 | `defer stopExpirer()` 實際不會執行（`r.Run` 阻塞、失敗走 `os.Exit`）；無錯誤行為，只是看似會優雅停止。 | PR 備註 |
| 5 | BE | /code-review | 低 | 高 | `backend/internal/repository/donation_repository.go:114-116` | 無（design 決策 3 刻意不加索引） | `status`、`created_at` 無索引，每小時全表掃描；目前資料量極小。 | PR 備註 |

- **結果**：通過
