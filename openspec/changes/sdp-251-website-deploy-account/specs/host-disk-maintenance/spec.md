## MODIFIED Requirements

### Requirement: 每週自動清理超過保留時間的 build cache
主機 SHALL 每週自動執行一次 build cache 清理，刪除超過保留時間（預設 168 小時）的所有 build cache，包含被多個建置共用的部分。排程 SHALL 在網站部署帳號 `website-deploy` 下執行，不需要 sudo。排程從舊 `deploy` 帳號搬到 `website-deploy` 之前（由刪除 `deploy` 帳號的後續 issue 執行），仍在 `deploy` 帳號下執行。

#### Scenario: 排程執行
- **WHEN** 到了排程時間（台灣時間每週日 05:00）
- **THEN** 清理以預設保留時間 168 小時執行，最近一週內產生的 build cache 保留不動

#### Scenario: 保留時間過短
- **WHEN** 呼叫清理時把保留時間設成小於 24 小時或格式不是 `<整數>h`
- **THEN** 清理以非零狀態結束，並且在此之前沒有執行任何 docker 指令
