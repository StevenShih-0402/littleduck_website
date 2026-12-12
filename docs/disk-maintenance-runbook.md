# 磁碟維護手冊

主機（與 mygo_v2_anon 共用的 Hetzner CX23，根磁碟 38G）的磁碟維護：每週清理 Docker build cache、限制 journald 大小。部署相關見 [deployment-runbook.md](deployment-runbook.md)，資料庫備份見 [db-backup-runbook.md](db-backup-runbook.md)。

## 1. 用量來源

- **Docker build cache**：主因。Woodpecker agent 掛主機的 `/var/run/docker.sock`，CI、scan 與 CD 的 `docker build` 都用主機的 daemon，mygo_v2_anon 也共用，cache 全部累積在同一處。映像與 build cache 實際放在 containerd（`/var/lib/containerd`），`du /var/lib/docker` 看不到大宗。
- 2026-12-07 的觀察：`docker system df` 的 Build Cache 23.03GB，標示可回收的只有 2.075GB；加 `-a` 才會清掉被共用的部分。
- **映像**：CI、scan、CD 結束時已 `docker image rm -f` 自己建的映像，不是累積主因。
- **journald**：沒有大小上限時會持續成長；以 `SystemMaxUse=200M` 限制（第 7 節）。
- **資料庫備份**：`/opt/littleduck-api/backups`，正常只有 3 份。

## 2. 排程與紀錄檔

腳本 `deploy/maintenance/docker-prune.sh` 隨 CD 部署包放到 `/opt/littleduck-api/docker-prune.sh`（staging、production 都帶，排程只裝在 production，整台主機一個排程）。

`website-deploy` 帳號的 crontab（SDP-253 搬移前仍在 `deploy` 帳號底下） 每週執行，主機為 UTC，週六 UTC 21:00 等於台灣週日 05:00（避開每日台灣 04:00 的備份）。不使用 `CRON_TZ`。

```
0 21 * * 6 sh /opt/littleduck-api/docker-prune.sh >> /opt/littleduck-api/maintenance/docker-prune.log 2>&1
```

安裝（保留既有的備份行，不要用 `crontab -e` 覆寫整份）：

```sh
mkdir -p /opt/littleduck-api/maintenance && chmod 700 /opt/littleduck-api/maintenance
(crontab -l 2>/dev/null; echo '0 21 * * 6 sh /opt/littleduck-api/docker-prune.sh >> /opt/littleduck-api/maintenance/docker-prune.log 2>&1') | crontab -
crontab -l   # 備份行與清理行都要在
```

移除：`crontab -e` 刪掉該行，腳本與紀錄檔留在主機上無害。

紀錄檔 `/opt/littleduck-api/maintenance/docker-prune.log`：每行以 UTC 時間戳開頭，每次執行含清理前後的 `df -P /`、`docker system df`、`Total reclaimed space`，用量達門檻時有 `WARN`，成功時最後一行為「清理完成」，失敗時有 `ERROR:`。每週約 20 行，不做輪替。

設定用環境變數：

| 變數 | 預設 | 說明 |
|------|------|------|
| `PRUNE_UNTIL` | `168h` | 保留時間，`<小時數>h`，須 >= 24h，不合法就非零退出 |
| `PRUNE_DISK_WARN_PCT` | `85` | 根磁碟用量警告門檻，1-100 的整數 |
| `PRUNE_LOCK_FILE` | `/tmp/littleduck-docker-prune.lock` | `flock` 鎖檔，已有清理在執行時直接失敗 |

腳本只執行 `docker builder prune -a -f --filter until=$PRUNE_UNTIL`。

## 3. 手動清理

```sh
sh /opt/littleduck-api/docker-prune.sh >> /opt/littleduck-api/maintenance/docker-prune.log 2>&1
```

要清得更積極時暫時縮短保留時間（下限 24h）：

```sh
PRUNE_UNTIL=24h sh /opt/littleduck-api/docker-prune.sh
```

## 4. 每月檢查

```sh
tail -n 40 /opt/littleduck-api/maintenance/docker-prune.log   # 每週都有「清理完成」，沒有 ERROR／WARN
df -h /
docker system df
journalctl --disk-usage                                      # 不超過約 200M
```

## 5. 磁碟滿時的處理順序

1. `df -h /`、`docker system df` 找出大宗。
2. `PRUNE_UNTIL=24h sh /opt/littleduck-api/docker-prune.sh`。
3. 仍不足時 `docker builder prune -a -f`（全清 build cache，下次建置全部重來）。
4. `journalctl --disk-usage`，需要時由有 sudo 的帳號 `sudo journalctl --vacuum-size=200M`。
5. 檢查 `/opt/littleduck-api/backups` 是否異常累積（正常只有 3 份）。
6. 恢復後確認 `littleduck-woodpecker-agent` 在執行、卡住的 pipeline 重跑，並跑 `ops/host-ops.toml` 的 health。

## 6. 禁止事項

| 指令 | 理由 |
|------|------|
| `docker volume prune` | 可能刪到 `littleduck-db` 等資料 volume，資料無法復原 |
| `docker image prune -a` | 會刪掉用來回滾的舊版映像 |
| `docker system prune`（含 `-a`、`--volumes`） | 會連帶刪除停止的容器、網路，`--volumes` 還會刪 volume |

`docker-prune.sh` 與其測試都確保不會呼叫這些指令。

## 7. journald 上限的套用與確認

`website-deploy` 沒有 sudo，由有 sudo 的帳號手動套用一次（設定檔 `deploy/maintenance/journald-littleduck.conf`，內容 `[Journal]` 段 `SystemMaxUse=200M`）：

```sh
scp deploy/maintenance/journald-littleduck.conf <有 sudo 的帳號>@<主機>:/tmp/
ssh -t <有 sudo 的帳號>@<主機> 'sudo install -D -m 644 /tmp/journald-littleduck.conf /etc/systemd/journald.conf.d/50-littleduck.conf && sudo systemctl restart systemd-journald && sudo journalctl --vacuum-size=200M && journalctl --disk-usage && rm /tmp/journald-littleduck.conf'
```

確認：`journalctl --disk-usage` 約 200M 以下。回滾：刪除 `/etc/systemd/journald.conf.d/50-littleduck.conf` 並 `sudo systemctl restart systemd-journald`。
