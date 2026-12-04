# Reference：GitLab（`glab`）

> 依 glab 官方文件撰寫，**尚未以實機 `--help` 確認**（撰寫時本機未安裝 `glab`）。`ldops doctor` 會印出安裝的版本；子指令或旗標與下表不同時以 `--help` 為準，比對不到的子指令一律 L2。

- 範圍：網關在子指令之後補上 `--repo <設定的 repo>`（可含多層群組，例：`acme/group/myapp`）。**不要**自帶 `--repo`／`-R`／`--group`／`-g`。
- 憑證：使用 `glab auth login` 的登入狀態；設定了 `token_env` 時，網關把該變數的值當成 `GITLAB_TOKEN` 傳給 `glab`。
- 秘密值：`glab variable set|update <名稱>` 未給 `--value` 時從 stdin 讀值，計畫寫 `stdin_secret = "<名稱>"`。`--value`／`-v` 一律拒收。

## 指令與分級

| argv | 分級 | 說明 |
|------|------|------|
| `["glab", "variable", "list"]` | L0 | |
| `["glab", "ci", "list"]` | L0 | |
| `["glab", "ci", "get"]` | L0 | `glab ci view` 是互動介面，不要用 |
| `["glab", "ci", "run"]` | L1 | 觸發 pipeline |
| `["glab", "ci", "retry", "<job-id>"]` | L1 | |
| `["glab", "variable", "set", "<名稱>"]`、`["glab", "variable", "update", "<名稱>"]` | L2 | 搭配 `stdin_secret`；需要遮罩時加 `--masked` |
| `["glab", "variable", "delete", "<名稱>"]` | L2 | |
| `["glab", "api", …]` | L2 | 不補範圍，路徑原樣送出，由 user 逐步核准 |
| `["glab", "repo", "delete"]`、`["glab", "repo", "archive"]` | 禁止 | |

## 計畫範例：新增 CI/CD 變數

```toml
role = "service-ops"

[[steps]]
id = "s1"
target = "gitlab"
tier = "L2"
command = ["glab", "variable", "set", "DEPLOY_KEY", "--masked"]
stdin_secret = "DEPLOY_KEY"
diff = "新增 CI/CD 變數 DEPLOY_KEY（masked，只列名稱）"
verify = ["glab", "variable", "list"]
rollback = ["glab", "variable", "delete", "DEPLOY_KEY"]
why = "部署 job 需要 DEPLOY_KEY"
```
