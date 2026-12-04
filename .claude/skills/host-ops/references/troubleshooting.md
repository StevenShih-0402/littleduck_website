# Playbook：查問題（L0）

服務掛掉、變慢、回錯誤時，依序觀察。每一步都是 L0，不需要核准。`<主機>`、`<服務>` 換成實際值。

## 1. 容器狀態

```bash
.claude/skills/ops-gateway/bin/ldops read <主機> -- docker compose ps
```

看每個服務的 `STATUS` 欄位：`Up`、`Restarting`、`Exited (code)`。有 `(unhealthy)` 就記下是哪個服務。

## 2. 近期 log

```bash
.claude/skills/ops-gateway/bin/ldops read <主機> -- docker compose logs --tail 200 --since 30m <服務>
```

找 `ERROR`、`Traceback`、`OOM`、`connection refused`、重啟循環。行數不夠時再加大 `--tail`（上限自行節制），**不要用 `-f`**。

## 3. 主機資源

```bash
.claude/skills/ops-gateway/bin/ldops read <主機> -- df -h
.claude/skills/ops-gateway/bin/ldops read <主機> -- free -m
.claude/skills/ops-gateway/bin/ldops read <主機> -- uptime
.claude/skills/ops-gateway/bin/ldops read <主機> -- docker stats --no-stream
```

判讀重點：

- 磁碟使用率 ≥ 90%，特別注意 `/` 與 docker 所在的分割區。
- 可用記憶體接近 0，swap 用量偏高。
- load average 長期高於 CPU 核數。
- 單一容器 CPU 或記憶體異常。

## 4. Docker 服務本身

```bash
.claude/skills/ops-gateway/bin/ldops read <主機> -- systemctl status docker --no-pager
.claude/skills/ops-gateway/bin/ldops read <主機> -- journalctl -u docker -n 100 --no-pager
```

## 5. 健康檢查

執行設定檔 `health` 列出的指令，原樣照抄。只有設定檔列出的才是 L0。例：

```bash
.claude/skills/ops-gateway/bin/ldops read <主機> -- curl -fsS http://127.0.0.1:8000/health
```

## 6. 應用程式 log 檔（有設定 read_paths 時）

```bash
.claude/skills/ops-gateway/bin/ldops read <主機> -- ls -la /var/log/myapp
.claude/skills/ops-gateway/bin/ldops read <主機> -- tail -n 200 /var/log/myapp/app.log
```

路徑換成設定檔 `read_paths` 內的實際位置。不在 `read_paths` 或位於 `deny_paths` 的路徑會被拒絕。

## 7. Hetzner 主機資訊（有設定 [hetzner] 時）

```bash
.claude/skills/ops-gateway/bin/ldops read <主機> -- hcloud server describe
```

## 回報

每項發現都附上產生它的指令。推測的原因和已確認的事實要分開寫。需要重啟、重新部署或改設定時，依 SKILL 步驟 4 寫成計畫，不要執行。
