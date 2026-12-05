# Reference：GitHub（`gh`）

> 依 `gh` 2.45.0 的 `--help` 撰寫。`ldops doctor` 會印出目前安裝的版本；版本差很多時以 `--help` 為準，比對不到的子指令一律 L2。

- 範圍：網關在子指令之後補上 `--repo <設定的 repo>`，並設 `GH_REPO`。**不要**自帶 `--repo`／`-R`／`--org`／`--user`。
- 憑證：使用 `gh auth login` 的登入狀態；設定了 `token_env` 時，網關把該變數的值當成 `GH_TOKEN` 傳給 `gh`。
- 秘密值：`gh secret set <名稱>` 未給 `--body` 時從 stdin 讀值，所以計畫寫 `stdin_secret = "<名稱>"` 即可。`--body`／`-b`／`--env-file`／`-f` 一律拒收；名稱之後多帶的位置參數會被當成秘密值拒收。

## 指令與分級

| argv | 分級 | 說明 |
|------|------|------|
| `["gh", "secret", "list"]` | L0 | 只列名稱與更新時間 |
| `["gh", "variable", "list"]` | L0 | Actions 變數（非秘密） |
| `["gh", "run", "list", "--limit", "10"]` | L0 | |
| `["gh", "run", "view", "<run-id>"]`、`["gh", "run", "view", "<run-id>", "--log"]` | L0 | `--log` 的輸出會經遮罩，超過 200 行只留頭尾 |
| `["gh", "workflow", "list"]`、`["gh", "workflow", "view", "<檔名>"]` | L0 | |
| `["gh", "pr", "list"]`、`["gh", "pr", "list", "--state", "open", "--search", "author:app/dependabot"]` | L0 | |
| `["gh", "pr", "view", "<編號或分支>"]` | L0 | 不可帶 PR URL：URL 會以自己的 repo 蓋過 `--repo`，網關一律拒絕 |
| `["gh", "workflow", "run", "<檔名>"]` | L1 | 觸發 workflow_dispatch |
| `["gh", "run", "rerun", "<run-id>"]`、`["gh", "run", "cancel", "<run-id>"]` | L1 | |
| `["gh", "secret", "set", "<名稱>"]` | L2 | 搭配 `stdin_secret` |
| `["gh", "secret", "delete", "<名稱>"]` | L2 | |
| `["gh", "variable", "set", "<名稱>", "--body", "<非秘密值>"]`、`["gh", "variable", "delete", "<名稱>"]` | L2 | 變數不是秘密；秘密請用 secret |
| `["gh", "api", "repos/<repo>"]`、`["gh", "api", "repos/<repo>/vulnerability-alerts"]`、`["gh", "api", "repos/<repo>/automated-security-fixes"]` | L0 | 唯讀白名單，見下方「`gh api`」 |
| `["gh", "api", "repos/<repo>/…", …]` 其餘 | L2 | 範圍內但不在白名單，或帶了非唯讀旗標 |
| `["gh", "repo", "delete"]`、`["gh", "repo", "archive"]` | 禁止 | |

`gh run watch` 會持續執行到 run 結束，不要用；改用 `gh run view`。

## `gh api`

網關不替 `api` 補 `--repo`，改為檢查端點：

- **端點必須寫出設定的 repo**：`repos/<repo>` 或其底下的路徑（開頭的 `/` 可省略，owner／repo 不分大小寫）。以下一律**拒絕**（`read` 與 `plan save` 都不收）：
  - 其他 repo 或 repo 以外的端點，例：`repos/other/repo`、`user`、`orgs/…`
  - `graphql`
  - placeholder，例：`repos/{owner}/{repo}`
  - 自帶 `--hostname`
  - 沒帶端點或帶了兩個以上
- **L0 唯讀白名單**：端點剛好是下列之一，且只帶唯讀旗標時才是 L0。
  - 端點：`repos/<repo>`（含 `security_and_analysis`）、`repos/<repo>/vulnerability-alerts`、`repos/<repo>/automated-security-fixes`
  - 唯讀旗標：`--jq`／`-q`、`--template`／`-t`、`--paginate`、`--include`／`-i`、`--silent`、`--cache`、`-X GET`／`--method GET`
- **其他一律 L2**：
  - 非 GET 的 `-X`／`--method`
  - `-f`／`-F`／`--raw-field`／`--field`：會讓 gh 自動改成 POST
  - `--input`、`-H`／`--header`、`--preview`、`--verbose`、其他不認得的旗標
  - 範圍內但不在白名單的端點，例：`repos/<repo>/hooks`

例：查 Dependabot alerts 是否開啟 → `ldops read github -- gh api repos/acme/myapp/vulnerability-alerts -i`（回 204 為開啟、404 為關閉）。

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
