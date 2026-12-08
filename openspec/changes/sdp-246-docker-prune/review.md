# 程式碼審查：sdp-246-docker-prune

## 第 1 輪 — PR 前 — 2026-12-09 00:49

- **範圍**：origin/main...HEAD（第 1 輪）
- **已審到**：3d6d8fd9ef1fb01f80d4459c44930ce4dc7956e1
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：deploy/ci/backend-bundle.sh、deploy/maintenance/docker-prune.sh、deploy/maintenance/test-docker-prune.sh、deploy/maintenance/journald-littleduck.conf（`deploy/**`）

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | reviewer | 中 | 高 | deploy/maintenance/test-docker-prune.sh:164-176、:190-192、:194-198 | 清理結果寫入紀錄 › 清理成功／清理後磁碟用量仍偏高／清理失敗；tasks 1.1 | 測試沒驗證紀錄含清理前後兩次的根磁碟與 Docker 用量：刪掉 docker-prune.sh 的 `snapshot 前`／`snapshot 後` 測試仍全過。WARN 案例只 grep `WARN`，未確認該行有用量與門檻；失敗案例未確認輸出不含「清理完成」。實際行為正確，缺測試涵蓋。建議補斷言：`grep -c '^system df$'` 為 2、輸出含清理前／後 `df -P /`、WARN 行含 `%` 與門檻值 | PR 備註 |

- **結果**：通過
