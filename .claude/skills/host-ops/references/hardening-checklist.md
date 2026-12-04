# Playbook：主機強化檢查（L0）

以唯讀方式檢查主機的基本安全設定。每一項回報「通過／不通過／無法判斷」，並附上依據的指令。

讀系統設定檔前，這些路徑必須在設定檔的 `read_paths` 內（範例設定檔已列出）：`/etc/ssh/sshd_config`、`/etc/ssh/sshd_config.d`、`/etc/docker/daemon.json`、`/etc/apt/apt.conf.d/20auto-upgrades`。沒列出時，該項記為「無法判斷：路徑不在 read_paths」，並建議 user 加入。

部分檔案需要 root 權限才能讀。deploy 帳號讀不到時，記為「無法判斷：權限不足」，不要嘗試提權。

## 1. SSH 只用金鑰

```bash
.claude/skills/ops-gateway/bin/ldops read <主機> -- cat /etc/ssh/sshd_config
.claude/skills/ops-gateway/bin/ldops read <主機> -- ls /etc/ssh/sshd_config.d
```

- 通過：`PasswordAuthentication no`、`PermitRootLogin no` 或 `prohibit-password`、`KbdInteractiveAuthentication no`。
- `sshd_config.d` 內有檔案時要逐一 `cat`，後載入的設定會覆寫前面的設定。

## 2. 防火牆啟用

```bash
.claude/skills/ops-gateway/bin/ldops read <主機> -- systemctl is-active ufw
```

- 回傳 `active` 即通過。若主機使用 firewalld，改查 `systemctl is-active firewalld`。
- 規則細節需要 root，本 playbook 不檢查。

## 3. fail2ban

```bash
.claude/skills/ops-gateway/bin/ldops read <主機> -- systemctl is-active fail2ban
```

## 4. 自動安全更新

```bash
.claude/skills/ops-gateway/bin/ldops read <主機> -- systemctl is-enabled unattended-upgrades
.claude/skills/ops-gateway/bin/ldops read <主機> -- cat /etc/apt/apt.conf.d/20auto-upgrades
```

- 通過：服務為 `enabled`，且設定檔含 `APT::Periodic::Unattended-Upgrade "1";`。

## 5. 容器非 root、唯讀根目錄、移除 capability

先用 `docker compose ps` 取得容器名稱，再逐一檢查：

```bash
.claude/skills/ops-gateway/bin/ldops read <主機> -- docker inspect --format '{{.Name}} user={{.Config.User}} ro={{.HostConfig.ReadonlyRootfs}} capdrop={{.HostConfig.CapDrop}}' <容器>
```

- 通過：`user` 非空且不是 `root`／`0`、`ro=true`、`capdrop` 含 `ALL`。
- 不通過的項目要列出對應的 compose 設定建議（`user:`、`read_only: true`、`cap_drop: [ALL]`）。這屬於 repo 內 compose 檔的修改，交給開發 Agent。

## 6. docker log 大小限制

```bash
.claude/skills/ops-gateway/bin/ldops read <主機> -- cat /etc/docker/daemon.json
.claude/skills/ops-gateway/bin/ldops read <主機> -- docker inspect --format '{{.Name}} log={{.HostConfig.LogConfig.Type}} {{.HostConfig.LogConfig.Config}}' <容器>
```

- 通過：`daemon.json` 或容器設定含 `max-size`（例：`10m`），且有 `max-file`。

## 回報格式

| 項目 | 結果 | 依據 |
|------|------|------|
| SSH 只用金鑰 | 通過／不通過／無法判斷 | 指令與關鍵行（已遮罩） |
| … | … | … |

不通過的項目要附上建議做法，並標明歸屬：

- 主機系統設定（sshd、防火牆、套件）在 `app_dir` 之外，網關不提供變更，一律列為「需要 user 手動處理」並附單行指令。
- compose 檔屬於 repo 修改，交給開發 Agent。
