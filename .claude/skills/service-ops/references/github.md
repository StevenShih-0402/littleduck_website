# Reference：GitHub（`gh`）

> 依 `gh` 2.45.0 的 `--help` 撰寫。`ldops doctor` 會印出目前安裝的版本；版本差很多時以 `--help` 為準，比對不到的子指令一律 L2。

- 範圍：網關在子指令之後補上 `--repo <設定的 repo>`，並設 `GH_REPO`。**不要**自帶 `--repo`／`-R`／`--org`／`--user`。
- 憑證：使用 `gh auth login` 的登入狀態；設定了 `token_env` 時，網關把該變數的值當成 `GH_TOKEN` 傳給 `gh`。
- 秘密值：`gh secret set <名稱>` 未給 `--body` 時從 stdin 讀值，所以計畫寫 `stdin_secret = "<名稱>"` 即可。`--body`／`-b`／`--env-file`／`-f` 一律拒收。

## 指令與分級

| argv | 分級 | 說明 |
|------|------|------|
| `["gh", "secret", "list"]` | L0 | 只列名稱與更新時間 |
| `["gh", "variable", "list"]` | L0 | Actions 變數（非秘密） |
| `["gh", "run", "list", "--limit", "10"]` | L0 | |
| `["gh", "run", "view", "<run-id>"]` | L0 | `--log` 的輸出會經遮罩 |
| `["gh", "workflow", "list"]`、`["gh", "workflow", "view", "<檔名>"]` | L0 | |
| `["gh", "workflow", "run", "<檔名>"]` | L1 | 觸發 workflow_dispatch |
| `["gh", "run", "rerun", "<run-id>"]`、`["gh", "run", "cancel", "<run-id>"]` | L1 | |
| `["gh", "secret", "set", "<名稱>"]` | L2 | 搭配 `stdin_secret` |
| `["gh", "secret", "delete", "<名稱>"]` | L2 | |
| `["gh", "variable", "set", "<名稱>", "--body", "<非秘密值>"]`、`["gh", "variable", "delete", "<名稱>"]` | L2 | 變數不是秘密；秘密請用 secret |
| `["gh", "api", …]` | L2 | 無法判斷 method，不補 `--repo`（以 `GH_REPO` 為預設） |
| `["gh", "repo", "delete"]`、`["gh", "repo", "archive"]` | 禁止 | |

`gh run watch` 會持續執行到 run 結束，不要用；改用 `gh run view`。

## 計畫範例：新增 Actions secret

```toml
role = "service-ops"

[[steps]]
id = "s1"
target = "github"
tier = "L2"
command = ["gh", "secret", "set", "DEPLOY_KEY"]
stdin_secret = "DEPLOY_KEY"
diff = "新增 Actions secret DEPLOY_KEY（只列名稱）"
verify = ["gh", "secret", "list"]
rollback = ["gh", "secret", "delete", "DEPLOY_KEY"]
why = "部署 workflow 需要 DEPLOY_KEY"
```

覆寫既有 secret 時，舊值讀不回來：`rollback = "none"`，`rollback_note` 說明舊值無法還原。
