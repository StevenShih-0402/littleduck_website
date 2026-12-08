# Design：主機每週定期清理 Docker build cache（SDP-246）

## Context

動機見 proposal.md「Why」，行為契約見 `specs/host-disk-maintenance/spec.md`。

現況與限制（以程式碼、runbook 與 SDP-212 的維運紀錄為準）：

- 主機是與 mygo_v2_anon 共用的 Hetzner CX23，根磁碟 38G。四個 host-ops 目標（api／web 的 production、staging）與 Woodpecker server、agent 都在這台，SSH 別名 `littleduck-hetzner`。
- `deploy` 帳號在 `docker` 群組、**沒有 sudo**，可以使用 crontab：SDP-212 任務 4.2 確認 `CRONTAB_OK`，主機時區 **UTC（+0000）**，crontab 已有一行每日 `0 20 * * *` 的資料庫備份。
- Woodpecker agent 掛主機的 `/var/run/docker.sock`（`deploy/woodpecker/docker-compose.yml`），CI 與 scan 的 `docker build` 與 CD 都用主機的 Docker daemon，所以 build cache 全部累積在主機 daemon。
- CI、scan 與 CD 結束時已 `docker image rm -f` 掉自己建的映像（`.woodpecker/*.yaml` 的 cleanup 步驟），持續累積的是 build cache，不是映像。
- 2026-12-07 的觀察：`docker system df` 的 Build Cache 23.03GB，標示可回收的只有 2.075GB；加 `-a` 才會清掉被共用的部分。映像與 build cache 實際放在 containerd（`/var/lib/containerd`），`du /var/lib/docker` 只有 1.5G。
- CD（`.woodpecker/cd-backend-production.yaml`）把 `deploy/ci/backend-bundle.sh` 組出的 `bundle/` 以 scp 上傳到 `/opt/littleduck-api/`，不刪除目錄內其他檔案；SDP-212 的 `db-backup.sh` 就是這樣上主機的。
- `docs/deployment-runbook.md` 第 3 節寫著「每次部署都會留下舊映像，要定期 `docker image prune`」，與本 issue 的禁止事項衝突，要一起更正。
- 維運網關：`docker system df` 與 crontab 安裝都比對不到 L0／L1 規則，屬 L2（逐步核准即可執行），SDP-212 的 crontab 安裝就是這樣做的。

## Goals / Non-Goals

**Goals:**

- 每週自動清掉超過一週的 build cache，避免根磁碟再次被塞滿。
- journal 有持久的大小上限。
- 每次清理都有紀錄可查；runbook 寫明手動清理與磁碟滿時的處理方式。

**Non-Goals:**

- 磁碟用量的主動通知（Email、Slack 等）。本次只在紀錄檔寫 `WARN`，告警另開 issue 評估（issue 原文也標示「要另外評估」）。
- 移除停用的 `littleduck-drone-server`、`littleduck-drone-runner`。`docs/deployment-runbook.md` 第 8 節已列為「另開 issue」的待辦，且需要 sudo 與 DNS、憑證的順序處理，不併入本次。
- 調整 `ops/host-ops.toml`（containers 允許清單、`docker system df` 分級）。本次的維運步驟以 L2 逐步核准即可完成，不需要放寬；而且 `ops/` 不在本次寫入範圍。
- 清理 dangling 映像、停止的容器、Trivy 快取（`/var/cache/woodpecker-trivy`）。CI 已自行刪除建置映像，這幾項不是本次的主因。
- Staging 主機目錄的排程：整台主機只需要一個排程，放在 production 目錄。
- 把腳本測試加進 Woodpecker CI（與 SDP-212 相同，另評估）。

## Decisions

### D1 排程放在 `deploy` 帳號的 crontab，腳本隨部署包上主機

- **選擇**：新增 `deploy/maintenance/docker-prune.sh`，由 `deploy/ci/backend-bundle.sh` 帶進部署包，CD 部署時放到 `/opt/littleduck-api/docker-prune.sh`；`deploy` 的 crontab 每週呼叫一次。
- **理由**：
  - `deploy` 已確認可用 crontab、可操作 docker，不需要 sudo（SDP-212 4.2）；
  - 腳本跟著正常發布更新，不需要另外手動上傳；
  - 與 `db-backup.sh` 同一套做法，維運者只要記一種模式。
- **替代方案**：
  - root crontab 或 systemd timer：要 sudo，而且多一個 root 權限的定期工作，不採用；
  - 常駐容器（例：在 compose 加一個定期清理服務）：要掛 docker.sock 並常駐佔記憶體，主機記憶體本來就吃緊，不採用；
  - 放在 `/opt/woodpecker`：該目錄不在 CD 部署範圍，更新要手動，不採用。

### D2 只用 `docker builder prune -a --filter until=168h`

- 指令固定為 `docker builder prune -a -f --filter until=${PRUNE_UNTIL}`，`PRUNE_UNTIL` 預設 `168h`。
  - `-a`：連被共用、未標示為可回收的 cache 一起清（2026-12-07 觀察到只有 2GB 標示可回收）；
  - `until=168h`：最近一週內的 cache 保留，平常的建置仍能命中快取；
  - BuildKit 不會刪除建置中正在使用的 cache 紀錄，排程與建置撞到時不會中斷建置。
- `PRUNE_UNTIL` 必須符合 `^[0-9]+h$` 且數值 >= 24，**在任何 docker 指令之前檢查**，不符就非零退出。下限避免手誤設成 `1h` 等於全清；磁碟滿時需要全清，runbook 另寫手動指令（D6）。
- 腳本**不得**出現 `volume prune`、`image prune`、`system prune`、`container prune`：
  - `docker volume prune` 可能刪到 `littleduck-db` 等資料 volume；
  - `docker image prune -a` 會刪掉用來回滾的舊版映像；
  - `docker system prune` 會連帶刪除停止的容器與網路。
- 測試以靜態檢查與假 `docker` 的呼叫紀錄兩種方式確認（D5）。

### D3 腳本行為與紀錄格式

- POSIX `sh`、`set -eu`，檔頭註解寫用途、用法與排程（同 `deploy/backup/db-backup.sh`）。用法：`docker-prune.sh`（不帶參數）。
- 設定只用環境變數，不讀 env 檔：

  | 變數 | 預設 | 用途 |
  |------|------|------|
  | `PRUNE_UNTIL` | `168h` | 保留時間（D2） |
  | `PRUNE_DISK_WARN_PCT` | `85` | 根磁碟用量警告門檻（1–100 的整數，不符就非零退出） |
  | `PRUNE_LOCK_FILE` | `/tmp/littleduck-docker-prune.lock` | `flock` 鎖檔 |

- 執行順序：檢查設定 → 取得鎖（拿不到就記錯誤並非零退出）→ 記錄開始 → 清理前 `df -P /` 與 `docker system df` → build cache 清理 → 記錄釋放空間（清理輸出的 `Total reclaimed space` 那行）→ 清理後 `df -P /` 與 `docker system df` → 用量達門檻時記 `WARN` → 記錄「清理完成」。
- 每行輸出以 `YYYY-MM-DDTHH:MM:SSZ` 開頭（同 `db-backup.sh` 的 `log()`）；多行的指令輸出逐行加時間戳。錯誤以 `ERROR:` 開頭寫到 stderr 並非零退出。
- 紀錄檔：crontab 以 `>> /opt/littleduck-api/maintenance/docker-prune.log 2>&1` 附加。每週約 20 行，一年約 1000 行，不做輪替。`maintenance/` 目錄由維運任務建立（700）。

### D4 排程時間：台灣時間每週日 05:00

- crontab 寫 `0 21 * * 6`：主機為 UTC，週六 UTC 21:00 等於台灣週日 05:00。
- 避開每日台灣 04:00（UTC 20:00）的資料庫備份；週末清晨建置最少。
- 不依賴 `CRON_TZ`（同 SDP-212 D5）。
- 安裝時保留 crontab 既有的備份行：用 `(crontab -l; echo …) | crontab -` 附加，不覆寫。

### D5 測試：假 `docker` 指令，不碰本機 Docker

- `deploy/maintenance/test-docker-prune.sh` 在暫存目錄放一支假 `docker`（shell 腳本），把每次呼叫的參數附加到呼叫紀錄檔，並依環境變數決定 `builder prune` 成功或失敗；測試時把它放在 `PATH` 最前面。真實的 `docker builder prune` 會清掉開發者或 integrator 本機的 build cache，所以測試**不得**呼叫真的 docker。
- 案例：
  - 預設設定成功：呼叫紀錄**恰好**包含 `builder prune -a -f --filter until=168h`，其餘呼叫都只是 `system df`；輸出最後一行含「清理完成」，每行有時間戳；
  - 呼叫紀錄沒有任何 `volume`、`image`、`container`、`system prune`；並對腳本原始碼做相同的靜態 grep；
  - `PRUNE_UNTIL=1h`、`23h`、`7d`、空字串：非零退出，呼叫紀錄為空（沒有呼叫 docker）；`PRUNE_UNTIL=24h` 成功且參數為 `until=24h`；
  - 假 docker 讓 `builder prune` 失敗：非零退出、輸出有 `ERROR:`；
  - `PRUNE_DISK_WARN_PCT=0` 時輸出有 `WARN`；`=100` 時沒有（測試機磁碟不會剛好 100%）；`=abc`、`=101`：非零退出且沒有呼叫 docker；
  - 鎖已被另一個 `flock` 持有時：非零退出，且沒有呼叫 `builder prune`。
- 結束時清掉暫存目錄，最後一行印 `PASS`。不需要 Docker、不需要網路。

### D6 journald：設定持久上限，不排程 vacuum

- **選擇**：新增 `deploy/maintenance/journald-littleduck.conf`（`[Journal]` 段 `SystemMaxUse=200M`），由 user 以 sudo 放到 `/etc/systemd/journald.conf.d/50-littleduck.conf`，重新啟動 `systemd-journald`，再執行一次 `journalctl --vacuum-size=200M` 立刻收斂既有紀錄。
- **理由**：
  - `deploy` 沒有 sudo，排程 `journalctl --vacuum-size` 只能放在 root 的 crontab，等於多一個 root 定期工作；
  - 設定上限後 journald 會自己維持，不需要排程，也不受排程失敗影響。
- **替代方案**：root crontab 每週 vacuum（理由同上，不採用）。
- 這一步需要 sudo，維運 Agent（以 `deploy` 身分經 ldops）做不到，列為 user 手動任務。檔案放在 repo 只是為了可審查與可重現，不進部署包。

### D7 runbook

新增 `docs/disk-maintenance-runbook.md`，章節：

1. 用量來源：build cache 在 containerd、Woodpecker 與 CD 共用主機 daemon、mygo 共用、journald 上限。
2. 排程：crontab 行、時間換算、紀錄檔位置、安裝與移除方式（保留備份行）。
3. 手動清理：`sh /opt/littleduck-api/docker-prune.sh`，以及暫時改 `PRUNE_UNTIL=24h`。
4. 每月檢查：`tail` 紀錄檔、`df -h /`、`docker system df`、`journalctl --disk-usage`。
5. 磁碟滿時的處理順序：
   1. `df -h /`、`docker system df` 找出大宗；
   2. `PRUNE_UNTIL=24h sh /opt/littleduck-api/docker-prune.sh`；
   3. 仍不足時 `docker builder prune -a -f`（全清 build cache，下次建置全部重來）；
   4. `journalctl --disk-usage`，需要時由有 sudo 的帳號 `journalctl --vacuum-size=200M`；
   5. 檢查 `/opt/littleduck-api/backups` 是否異常累積（正常只有 3 份）；
   6. 恢復後確認 `littleduck-woodpecker-agent` 在執行、卡住的 pipeline 重跑，並跑 `ops/host-ops.toml` 的 health。
6. 禁止事項：`docker volume prune`、`docker image prune -a`、`docker system prune`（含 `-a`、`--volumes`）與理由。
7. journald 上限的套用與確認步驟（D6）。

`docs/deployment-runbook.md`：開頭導覽加一句連到新 runbook；第 3 節「要定期 `docker image prune`」改為「build cache 由每週排程清理，見磁碟維護 runbook；不要 `docker image prune -a`」。

## 資料流

```mermaid
flowchart LR
    %% 宣告區
    Cron(["crontab 每週觸發"])
    CheckConfig{"設定合法？"}
    RejectConfig(["拒絕，非零退出"])
    TakeLock{"取得鎖？"}
    RejectLock(["已在執行，非零退出"])
    MeasureBefore("記錄清理前用量")
    Prune("builder prune -a until")
    PruneOk{"清理成功？"}
    PruneFail(["記錄錯誤，非零退出"])
    MeasureAfter("記錄清理後用量")
    OverWarn{"用量達門檻？"}
    LogWarn("記錄 WARN")
    Done(["記錄清理完成"])
    LogFile[("docker-prune.log")]
    BuildCache[("主機 build cache")]

    subgraph HostBox["Production 主機"]
        CheckConfig
        TakeLock
        MeasureBefore
        Prune
        PruneOk
        MeasureAfter
        OverWarn
        LogWarn
        BuildCache
        LogFile
    end

    %% 連線區
    Cron ==> CheckConfig
    CheckConfig -- "否" --> RejectConfig
    CheckConfig == "是" ==> TakeLock
    TakeLock -- "否" --> RejectLock
    TakeLock == "是" ==> MeasureBefore
    MeasureBefore ==> Prune
    Prune -.-> BuildCache
    Prune ==> PruneOk
    PruneOk -- "否" --> PruneFail
    PruneOk == "是" ==> MeasureAfter
    MeasureAfter ==> OverWarn
    OverWarn -- "是" --> LogWarn
    LogWarn --> Done
    OverWarn == "否" ==> Done
    Done -.-> LogFile
```

- 設定檢查在任何 docker 指令之前（D2）；保留時間預設 168h、下限 24h；警告門檻預設 85%。
- 所有輸出（含錯誤）都由 crontab 附加到 `/opt/littleduck-api/maintenance/docker-prune.log`。
- 依據：`deploy/backup/db-backup.sh`（同一套腳本慣例）、`deploy/ci/backend-bundle.sh`、`deploy/woodpecker/docker-compose.yml`（新增的 `deploy/maintenance/docker-prune.sh` 尚未實作）。

## 元件互動時序

本次沒有前端，也沒有 HTTP API，所以不畫前後端互動時序圖，改畫排程清理與合併後上線兩段的元件互動。

```mermaid
sequenceDiagram
    participant Cron as crontab
    participant Script as docker-prune.sh
    participant Daemon as Docker daemon
    participant Log as 紀錄檔

    Cron->>Script: 每週執行
    Script->>Script: 檢查 PRUNE_UNTIL、門檻、取得鎖
    Script->>Daemon: system df
    Daemon-->>Script: 清理前用量
    Script->>Daemon: builder prune -a -f --filter until=168h
    Note over Daemon: 只刪超過 168h 的 cache，建置中使用的不刪
    Daemon-->>Script: Total reclaimed space
    Script->>Daemon: system df
    Daemon-->>Script: 清理後用量
    Script-->>Log: 時間戳、前後用量、釋放空間、WARN、清理完成
```

```mermaid
sequenceDiagram
    participant Main as 主對話
    participant Pokota as service-ops
    participant Woodpecker as Woodpecker
    participant Nana as host-ops
    participant Host as 主機 deploy
    participant User as user

    Main->>Pokota: 3.1 Deploy production
    Pokota->>Woodpecker: 觸發 deployment
    Woodpecker->>Host: scp 部署包含 docker-prune.sh
    Main->>Nana: 3.2 建 maintenance/、手動清理一次
    Nana->>Host: 執行並比對前後用量
    Main->>Nana: 3.3 安裝每週 crontab
    Nana->>Host: 附加 crontab 行，保留備份行
    Main->>User: 3.4 以 sudo 套用 journald 上限
    User->>Host: 放設定、重啟 journald、vacuum
```

- 3.1 若 `woodpecker-cli` 觸發失敗（SDP-212 曾回 404），改由 user 在 Woodpecker 網頁按 Deploy production。
- 每一步維運都經 user 核准（ldops L2 逐步）；3.4 需要 sudo，不派維運 Agent。
- 依據：`docs/cicd.md`「Deploy（人工核准）」、`ops/host-ops.toml`、SDP-212 的維運紀錄。

## Risks / Trade-offs

- [mygo_v2_anon 的 build cache 一起被清] → 只清超過一週的 cache，只影響 mygo 下次建置的速度，不影響運行中的服務；user 已確認 mygo 可以接受（Q1）。
- [containerd image store 下 build cache 與映像共用快照，清理後釋放的實際空間可能少於 `docker system df` 顯示的數字] → 3.2 第一次手動清理時比對 `df -h /` 前後差異；釋放不足時在 handoff 記錄並另開 issue 追查，不在排程擴大清理範圍。
- [清理後第一次建置變慢] → 保留最近一週的 cache；排程在週末清晨。
- [第一次清理約 20GB，I/O 尖峰影響 Production] → 3.2 選離峰手動執行；之後每週只清一週份量。
- [排程沒有跑或一直失敗沒人發現] → 紀錄檔每次都有時間戳與結果；runbook 寫每月檢查方式；主動告警另開 issue。
- [`deploy` 在 docker 群組等同 root] → 既有狀況，本次不改變權限；腳本只呼叫固定的兩種 docker 子指令。
- [CD 的 scp 覆寫部署目錄] → 紀錄檔放在 `maintenance/` 子目錄，不在部署包內，不會被覆寫。

## Migration Plan

1. 合併後 Deploy `production`，把 `docker-prune.sh` 帶到 `/opt/littleduck-api/`。
2. 建立 `/opt/littleduck-api/maintenance/`，離峰手動執行一次，確認 Build Cache 下降、`df -h /` 留有足夠空間。
3. 安裝每週 crontab，下個週日確認紀錄檔有新的一筆「清理完成」。
4. user 以 sudo 套用 journald 上限並 vacuum 一次。

**回滾**：`crontab -e` 刪掉該行即停止清理；腳本與紀錄檔留在主機上無害。journald 上限：刪除 `/etc/systemd/journald.conf.d/50-littleduck.conf` 並重啟 `systemd-journald`。沒有 schema 或 API 變動，不是不相容的 schema 變更。

## 部署備註

- 不需要新的環境變數、CI secret 或 DNS 記錄；不動 api 的 `.env`。
- 主機上新增：`/opt/littleduck-api/docker-prune.sh`（CD）、`/opt/littleduck-api/maintenance/`（700，維運建立）、`deploy` crontab 一行、`/etc/systemd/journald.conf.d/50-littleduck.conf`（user 以 sudo 放置）。

## 執行驗證觀察點

腳本不屬於 api 或前端服務；真實執行 `docker builder prune` 會清掉檢查機器的 build cache，所以觀察點只跑測試、設定防護與部署包，不在本機跑真的清理。在 worktree 根目錄執行：

1. `sh deploy/maintenance/test-docker-prune.sh; echo "exit=$?"` → 最後兩行為 `PASS` 與 `exit=0`
2. `PRUNE_UNTIL=1h sh deploy/maintenance/docker-prune.sh; echo "exit=$?"` → stderr 有拒絕訊息並點名 `1h`，`exit=` 不是 `0`（設定檢查在任何 docker 指令之前，不會清到本機 cache）
3. `grep -nE '(volume|image|container|system) prune' deploy/maintenance/docker-prune.sh; echo "matches=$?"` → 沒有任何符合行，最後一行為 `matches=1`
4. `printf 'ghcr.io/x/littleduck-api:0.0.0-test\n' > .image-ref && API_HOST=api.example.com sh deploy/ci/backend-bundle.sh production >/dev/null && test -f bundle/docker-prune.sh && echo bundled; rm -rf bundle .image-ref` → `bundled`（需要 `envsubst`；跑完 `git status` 不得留下 `bundle/` 與 `.image-ref`）

## 變異測試目標

本專案尚未設定變異測試指令，integrator 會記為略過；仍標出本次的關鍵邏輯：

- `deploy/maintenance/docker-prune.sh`：`PRUNE_UNTIL` 格式與 24h 下限檢查（在 docker 指令之前）、`PRUNE_DISK_WARN_PCT` 檢查與門檻比較、清理失敗時非零退出、拿不到鎖時不清理。

## 已自行決定的事項

以下依程式碼、SDP-212 維運紀錄與 issue 內容決定，user 不同意時可修訂提案：

| 事項 | 決定 | 依據 |
|------|------|------|
| 排程帳號 | `deploy` 的 crontab | SDP-212 4.2 已確認 `CRONTAB_OK`、主機 UTC，`deploy` 在 docker 群組（D1） |
| journald | 設定持久上限 `SystemMaxUse=200M`，不排程 vacuum；由 user 以 sudo 套用 | `deploy` 沒有 sudo（D6） |
| `ops/host-ops.toml` | 不調整；維運步驟以 L2 逐步核准執行 | SDP-212 的 crontab 安裝同樣以 L2 完成（Non-Goals） |
| 停用的 Drone 容器 | 不在本次移除，沿用 `deployment-runbook.md` 第 8 節的另開 issue 待辦 | 需要 sudo 與 DNS、憑證順序處理（Non-Goals） |
| 磁碟告警 | 只在紀錄檔寫 `WARN`（85%），主動通知另開 issue | issue 原文標示要另外評估（Non-Goals） |
| 排程時間 | 台灣時間每週日 05:00（`0 21 * * 6`） | 避開每日 04:00 的備份（D4） |

## 已確認的決策（2026-12-09）

| 問題 | user 的決定 | 落在 |
|------|-------------|------|
| Q1 mygo_v2_anon 的 build cache 一起被清 | 接受；安裝每週排程，只清超過一週的 build cache | D1、D2、任務 3.3 |
| Q2 後端 Agent 寫入 `deploy/`、`docs/` | 比照 SDP-212：主對話在派後端 Agent 前，把主 repo `CLAUDE.md` 的「後端子目錄」暫改為 `backend/、deploy/、docs/`，合併後還原 | tasks.md 開頭說明、proposal.md「寫入範圍」 |

## Open Questions

無。
