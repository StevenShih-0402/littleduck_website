# Spec Delta：db-backup

## Purpose

規範 Production 網站資料庫的定時加密備份、本機與異地保留、備份檔的存取權限與還原演練，確保主機或 volume 損毀時資料可以復原，且備份不外洩個資。

## ADDED Requirements

### Requirement: 只備份網站的資料庫容器

備份與還原工具 SHALL 只操作名稱為 `littleduck-db`、`littleduck-db-staging` 或測試用的 `littleduck-db-test` 開頭的資料庫容器。指定其他容器名稱時 MUST 在執行任何 docker 指令之前失敗結束（非零退出碼），不得讀取、停止或修改同主機上其他專案（例如 mygo_v2_anon）的容器、volume 或網路。

#### Scenario: 預設備份 Production 容器
- **WHEN** 未指定資料庫容器名稱就執行備份
- **THEN** 備份對象為 `littleduck-db`

#### Scenario: 拒絕其他專案的容器
- **WHEN** 指定的資料庫容器名稱不符合允許清單（例如 `mygo-db`）
- **THEN** 備份以非零退出碼結束，錯誤訊息說明拒絕原因，且沒有執行任何 `docker exec` 或 `docker run`

### Requirement: 定時產生加密備份

Production 主機 SHALL 依排程（每日台灣時間 04:00）對網站資料庫產生完整備份。備份內容 MUST 在寫入任何磁碟或傳出主機之前，以非對稱加密的公鑰完成加密；磁碟上與異地儲存都 MUST NOT 出現未加密的 dump。每份備份 MUST 附帶加密檔的 SHA-256 校驗值。

#### Scenario: 排程產生一份新備份
- **WHEN** 排程時間到達且資料庫正常
- **THEN** 備份目錄多出一份以 UTC 時間戳命名的加密備份與對應的校驗檔，並在記錄檔留下成功訊息

#### Scenario: 磁碟上沒有明文 dump
- **WHEN** 備份執行中或執行完成
- **THEN** 備份目錄內只有加密後的檔案、校驗檔與記錄檔，沒有可直接用 `pg_restore` 讀取的檔案

#### Scenario: 備份失敗不留半成品
- **WHEN** dump、加密或寫檔任一步失敗
- **THEN** 以非零退出碼結束、刪除本次的暫存檔，既有備份不受影響

### Requirement: 本機與異地保留份數

每份新備份 SHALL 上傳到異地儲存；上傳成功後，本機只保留最近 N 份、異地只保留最近 M 份（N、M 由設定決定）。輪替 MUST 只刪除符合備份命名規則的檔案，MUST 永遠保留最新一份，且上傳失敗時 MUST NOT 執行任何刪除。

#### Scenario: 超過保留份數時刪除最舊的
- **WHEN** 上傳成功後本機有 N+1 份備份
- **THEN** 刪除最舊的一份，本機剩 N 份，異地同理保留 M 份

#### Scenario: 上傳失敗不輪替
- **WHEN** 異地上傳失敗
- **THEN** 以非零退出碼結束，本機與異地的既有備份都不刪除

#### Scenario: Production 的保留份數
- **WHEN** Production 連續多日排程備份成功
- **THEN** 本機只保留最近 3 份，異地只保留最近 14 份

#### Scenario: 不刪除其他檔案
- **WHEN** 備份目錄或異地路徑內有不符合命名規則的檔案
- **THEN** 輪替不刪除這些檔案

### Requirement: 備份檔與憑證的存取權限

本機備份目錄 SHALL 只有部署帳號可讀寫（目錄 700、檔案 600）。異地儲存的憑證與加密設定 MUST 放在獨立的設定檔（權限 600），MUST NOT 放進 api 容器讀取的 `.env`。主機上 MUST 只有加密用的公鑰；解密用的私鑰 MUST NOT 存放在 Production 主機或寫進版控，也不得出現在指令列參數或記錄檔中。異地儲存位置 MUST 設定為非公開存取。

#### Scenario: 主機上沒有私鑰
- **WHEN** 檢查 Production 主機上的備份設定目錄
- **THEN** 只找得到公鑰檔，找不到能解密備份的私鑰

#### Scenario: 新備份的權限
- **WHEN** 備份產生新檔案
- **THEN** 檔案權限為 600，備份目錄權限為 700

#### Scenario: api 容器讀不到備份憑證
- **WHEN** 檢查 api 容器的環境變數
- **THEN** 其中沒有任何異地儲存憑證或備份加密設定

### Requirement: 還原演練

專案 SHALL 提供還原演練工具，在持有私鑰的維運者本機執行：把一份加密備份驗證校驗值、解密後還原到一個臨時且不連任何網路的 PostgreSQL 16 容器，輸出每個資料表的筆數，結束時（成功或失敗）MUST 移除該臨時容器與其資料。演練 MUST NOT 連線或寫入 Production 資料庫。

#### Scenario: 演練成功
- **WHEN** 以一份有效的加密備份與解密金鑰執行還原演練
- **THEN** 還原無錯誤，輸出各資料表名稱與筆數，最後一行表示演練成功，臨時容器已移除

#### Scenario: 校驗值不符
- **WHEN** 備份檔的 SHA-256 與校驗檔不一致
- **THEN** 不進行解密與還原，以非零退出碼結束

#### Scenario: 還原失敗仍清理
- **WHEN** 解密或 `pg_restore` 失敗
- **THEN** 以非零退出碼結束，臨時容器已被移除

### Requirement: 還原 runbook 與演練紀錄

`docs/` SHALL 有一份資料庫備份與還原 runbook，內容包含：備份機制與排程、主機初次設定、手動備份、從異地取回並還原到 Production 的步驟、還原演練步驟，以及演練紀錄表（日期、使用的備份、資料表筆數比對、結果）。每次演練後 MUST 在紀錄表追加一列。

#### Scenario: 依 runbook 還原
- **WHEN** 維運者依 runbook 的還原步驟操作
- **THEN** 不需要查閱其他文件就能取得備份、解密並還原到指定的 PostgreSQL
