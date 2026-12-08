# host-disk-maintenance Specification

## Purpose
規範與 mygo_v2_anon 共用的 Hetzner 主機上，Docker build cache 與 systemd journal 的磁碟用量控制：定期清理、清理紀錄，以及清理時不得碰觸資料 volume 與回滾用映像的安全界線。

## Requirements

### Requirement: 每週自動清理超過保留時間的 build cache
主機 SHALL 每週自動執行一次 build cache 清理，刪除超過保留時間（預設 168 小時）的所有 build cache，包含被多個建置共用的部分。排程 SHALL 在 `deploy` 帳號下執行，不需要 sudo。

#### Scenario: 排程執行
- **WHEN** 到了排程時間（台灣時間每週日 05:00）
- **THEN** 清理以預設保留時間 168 小時執行，最近一週內產生的 build cache 保留不動

#### Scenario: 保留時間過短
- **WHEN** 呼叫清理時把保留時間設成小於 24 小時或格式不是 `<整數>h`
- **THEN** 清理以非零狀態結束，並且在此之前沒有執行任何 docker 指令

### Requirement: 清理不得刪除資料 volume、容器與映像
清理 MUST NOT 刪除任何 Docker volume、容器或映像（含回滾用的舊版映像）；唯一允許的刪除動作是 build cache 清理。

#### Scenario: 只清 build cache
- **WHEN** 清理執行完畢
- **THEN** 它呼叫過的 docker 指令只有查詢用量與 build cache 清理，沒有任何 `volume`、`image`、`container`、`system` 的 prune

### Requirement: 清理結果寫入紀錄
每次清理 SHALL 把結果附加到主機上的紀錄檔，每一行帶 UTC 時間戳，內容包含清理前後的根磁碟用量、清理前後的 Docker 用量、釋放的空間與最後結果（成功或錯誤）。根磁碟用量達到門檻（預設 85%）時 SHALL 額外記一行警告。

#### Scenario: 清理成功
- **WHEN** 清理成功完成
- **THEN** 紀錄檔最後一筆為成功，且有清理前後的根磁碟與 Docker 用量

#### Scenario: 清理失敗
- **WHEN** build cache 清理指令失敗
- **THEN** 清理以非零狀態結束，紀錄檔有一行錯誤

#### Scenario: 清理後磁碟用量仍偏高
- **WHEN** 清理後根磁碟用量大於或等於門檻
- **THEN** 紀錄檔有一行警告，寫出目前用量與門檻

#### Scenario: 重疊執行
- **WHEN** 上一次清理尚未結束時又觸發一次
- **THEN** 第二次不執行任何清理，並以非零狀態結束

### Requirement: journal 有大小上限
主機的 systemd journal SHALL 設有持久的總大小上限 200MB，超過時由 journald 自動刪除最舊的紀錄，不依賴排程。

#### Scenario: 套用上限後
- **WHEN** 上限設定已套用並重新啟動 journald
- **THEN** `journalctl --disk-usage` 回報的用量不超過 200MB

### Requirement: 磁碟維護有操作手冊
專案 SHALL 有一份磁碟維護 runbook，寫明排程內容與紀錄檔位置、手動清理步驟、磁碟滿時的處理順序，以及禁止使用的清理指令。

#### Scenario: 磁碟滿時查手冊
- **WHEN** 維運者遇到根磁碟用量 100%
- **THEN** runbook 提供依序執行的檢查與清理步驟，並明列不得執行 `docker volume prune`、`docker image prune -a`、`docker system prune`
