# Reference：Cloudflare（網關內建 client `cf`）

> Cloudflare 不用外部 CLI：`cf` 是網關內建的簡易 API client（Python 標準庫呼叫 Cloudflare API v4），不需要另外安裝。`cf` 不是系統上的程式，只能經 `ldops` 使用。

- 範圍：zone 由設定的 `zone` 決定（網關先以名稱查 zone id）。**不要**自帶 `--zone`／`--zone-id`。
- 憑證：設定的 `token_env` 必填，存放 API token（只授權該 zone 的 `DNS:Edit` 即可）。token 只放在 request header，不出現在輸出與稽核紀錄。
- 名稱：`--name` 可寫相對名稱（`test` → `test.<zone>`）、完整名稱，或 `@` 代表 zone 本身。
- 只支援以下三個子指令，其他寫法會被拒絕。

## 指令與分級

| argv | 分級 | 說明 |
|------|------|------|
| `["cf", "dns", "list"]` | L0 | 可加 `--name`、`--type`、`--content` 篩選 |
| `["cf", "dns", "list", "--name", "<名稱>", "--type", "<型別>"]` | L0 | 有篩選卻沒有符合的記錄時結束碼 1：當作「記錄存在」的 verify |
| `["cf", "dns", "list", "--name", "<名稱>", "--absent"]` | L0 | 沒有符合的記錄時結束碼 0：當作「記錄已刪除」的 verify |
| `["cf", "dns", "create", "--type", "<型別>", "--name", "<名稱>", "--content", "<內容>"]` | L2 | 可加 `--ttl <秒>`（1 為自動）、`--proxied true|false` |
| `["cf", "dns", "delete", "<record-id>"]` | L2 | record id 從 `cf dns list` 取得 |
| `["cf", "dns", "delete", "--name", "<名稱>", "--type", "<型別>"]` | L2 | 條件必須剛好符合 1 筆才刪除；可加 `--content` 縮小範圍 |
| `["cf", "zone", "delete"]` | 禁止 | |

## 計畫範例：新增一筆測試 DNS 記錄再刪除

```toml
role = "service-ops"

[[steps]]
id = "add"
target = "cloudflare"
tier = "L2"
command = ["cf", "dns", "create", "--type", "TXT", "--name", "ldops-test", "--content", "hello"]
diff = "新增 TXT ldops-test.<zone> = hello"
verify = ["cf", "dns", "list", "--name", "ldops-test", "--type", "TXT"]
rollback = ["cf", "dns", "delete", "--name", "ldops-test", "--type", "TXT"]
why = "驗證 Replica 能操作 DNS"

[[steps]]
id = "del"
target = "cloudflare"
tier = "L2"
command = ["cf", "dns", "delete", "--name", "ldops-test", "--type", "TXT"]
diff = "刪除 TXT ldops-test.<zone>"
verify = ["cf", "dns", "list", "--name", "ldops-test", "--absent"]
rollback = ["cf", "dns", "create", "--type", "TXT", "--name", "ldops-test", "--content", "hello"]
why = "測試完畢移除"
```

刪除既有記錄前，先以 `cf dns list --name <名稱>` 記下原本的 type、content、ttl、proxied，寫進 rollback 的 `cf dns create`。
