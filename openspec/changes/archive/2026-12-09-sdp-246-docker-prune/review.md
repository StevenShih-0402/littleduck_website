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

## 第 1 輪 — PR 中 — 2026-12-09 01:03

- **範圍**：origin/main...HEAD（第 1 輪）
- **已審到**：89b3f7cacb0de33ea35c7784967c85b13f9b9419（收尾 HEAD）
- **審查指令**：
  - PR 中：CI 全綠（ci/woodpecker/pr/ci-backend、ci/woodpecker/pr/ci-frontend，pipeline 107）；`/code-review high /home/steven/side_projects/littleduck_website/wt/sdp-246-docker-prune origin/main...HEAD`；/security-review 已跑（`claude -p "/security-review"`，無達門檻的漏洞，強化建議併入 #1）；reviewer 評定模式（已派）
- **高風險檔案**：deploy/ci/backend-bundle.sh、deploy/maintenance/docker-prune.sh、deploy/maintenance/test-docker-prune.sh、deploy/maintenance/journald-littleduck.conf（`deploy/**`）
- **風險等級**：高 — 命中高風險檔案樣式 `deploy/**`；非破壞性 API 變更（`paths: {}`）；/security-review 無成立發現

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | /code-review、/security-review | 中 | 高 | deploy/maintenance/docker-prune.sh:8、:16、:38；docs/disk-maintenance-runbook.md:41 | 清理結果寫入紀錄 › 重疊執行；tasks 1.1 | 預設鎖檔在共用 /tmp、名稱固定；deploy 以外帳號（sudo/root、mygo）先跑過後鎖檔歸對方，deploy 的 cron 之後每次 exit 2、不再清理直到重開機。建議比照 db-backup.sh 放到 /opt/littleduck-api/maintenance/docker-prune.lock | PR 備註 |
| 2 | BE | /code-review | 中 | 高 | docs/disk-maintenance-runbook.md:9、:66-73；docs/deployment-runbook.md:187 | 磁碟維護有操作手冊 › 磁碟滿時查手冊；tasks 2.2 | runbook 稱映像非累積主因，但 staging cleanup 的 `docker image rm -f` 會留下 dangling 映像、production 舊 tag 無人清；第 5 節磁碟滿處理沒有映像一項。建議加 `docker image prune`（不加 -a）與保留回滾版本的舊 tag 清理說明 | PR 備註 |
| 3 | BE | /code-review | 低 | 高 | deploy/maintenance/docker-prune.sh:38 | 清理結果寫入紀錄（UTC 時間戳） | `exec 9>... \|\| fail` 的 fallback 跑不到（特殊內建重導向失敗即結束 shell），log 沒有時間戳與 `ERROR:` | PR 備註 |
| 4 | BE | /code-review | 低 | 中 | docs/disk-maintenance-runbook.md:63、:71、:91、:94 | journal 有大小上限 › 套用上限後 | `journalctl --disk-usage` 未加 sudo，非 systemd-journal／adm 成員看不到系統 journal，200M 檢查可能誤判 | PR 備註 |
| 5 | BE | /code-review | 低 | 高 | docs/disk-maintenance-runbook.md:27；tasks 3.3 | tasks 3.3 | crontab 安裝指令不可重複執行（重試會裝兩行），`crontab -l` 非預期失敗時備份行可能無聲消失 | PR 備註 |
| 6 | BE | /code-review | 低 | 低 | deploy/maintenance/docker-prune.sh:41、:63-64 | 清理結果寫入紀錄 › 清理後磁碟用量仍偏高 | df 解析失敗時 pct 非數字，比較出錯不中斷、不記 WARN | PR 備註 |
| 7 | BE | /code-review | 低 | 高 | deploy/maintenance/docker-prune.sh:24-30 | 每週自動清理 › 保留時間過短 | 部分成立：規格要求的檢查已做到；過大值（如 99999999h）在 builder prune 才失敗或誤報訊息，可加上限 | PR 備註 |
| 8 | BE | /code-review | 低 | 中 | deploy/maintenance/test-docker-prune.sh:85-91 | 清理結果寫入紀錄 › 重疊執行（測試） | 持有鎖的測試依賴固定 sleep 1，機器忙時可能誤報失敗；`kill` 只殺 flock | PR 備註 |

- **結果**：通過
