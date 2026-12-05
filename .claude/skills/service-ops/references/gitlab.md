# Reference：GitLab（`glab`）

> 依 `glab` 1.135.0 的 `--help` 確認。`ldops doctor` 會印出安裝的版本；子指令或旗標與下表不同時以 `--help` 為準，比對不到的子指令一律 L2。

- 範圍：網關在子指令之後補上 `--repo <設定的 repo>`（可含多層群組，例：`acme/group/myapp`）。**不要**自帶 `--repo`／`-R`／`--group`／`-g`。
- 憑證：使用 `glab auth login` 的登入狀態；設定了 `token_env` 時，網關把該變數的值當成 `GITLAB_TOKEN` 傳給 `glab`。
- 秘密值：`glab variable set|update <名稱>` 未給 `--value` 時從 stdin 讀值，計畫寫 `stdin_secret = "<名稱>"`。`--value`／`-v` 一律拒收；值也不能寫成名稱之後的第二個位置參數（`glab variable set <名稱> <值>`），多帶位置參數一律拒收。旗標 `-p` 是 `--protected`（不帶值），`-d`／`--description` 的描述文字不算位置參數。

## 指令與分級

| argv | 分級 | 說明 |
|------|------|------|
| `["glab", "variable", "list"]` | L0 | |
| `["glab", "ci", "list"]` | L0 | |
| `["glab", "ci", "get"]` | L0 | `glab ci view` 是互動介面，不要用 |
| `["glab", "ci", "trace", "<job-id 或 job 名稱>"]` | L0 | 讀 job log，見下方「job log」；不帶 job 會進互動選單，判 L2 |
| `["glab", "schedule", "list"]` | L0 | 列出 pipeline 排程 |
| `["glab", "ci", "run"]` | L1 | 觸發 pipeline |
| `["glab", "ci", "retry", "<job-id>"]` | L1 | |
| `["glab", "variable", "set", "<名稱>"]`、`["glab", "variable", "update", "<名稱>"]` | L2 | 搭配 `stdin_secret`；需要遮罩時加 `--masked` |
| `["glab", "variable", "delete", "<名稱>"]` | L2 | |
| `["glab", "api", "projects/<編碼 repo>"]`、`["glab", "api", "projects/<編碼 repo>/pipeline_schedules"]` | L0 | 唯讀白名單，見下方「`glab api`」 |
| `["glab", "api", "projects/<編碼 repo>/…", …]` 其餘 | L2 | 範圍內但不在白名單，或帶了非唯讀旗標 |
| `["glab", "repo", "delete"]`、`["glab", "repo", "archive"]` | 禁止 | |

`glab job` 只有 `artifact` 子指令，沒有 `glab job view`：看 job 狀態用 `glab ci get`，看 log 用 `glab ci trace`。

## job log

- `glab ci trace <job>` 必須指定一個 job（ID 或名稱，可加 `-p <pipeline-id>`／`-b <branch>`）。
- 輸出跟其他指令一樣經過遮罩，超過 200 行只留頭尾各 100 行；測試數、失敗數這類摘要通常在尾段。
- log 中的秘密只靠遮罩規則（名稱含 `TOKEN`／`SECRET`／`KEY` 等、`glpat-` token 等）擋住。專案應把 CI/CD 變數設為 masked，自訂名稱可加進 `[policy] extra_mask_names`。
- 對**執行中**的 job，`glab ci trace` 會一直串流，直到 120 秒逾時才停。先用 `glab ci get` 確認 job 已結束再讀。

## `glab api`

網關不替 `api` 補 `--repo`，改為檢查端點：

- **端點必須寫出設定的 repo**：`projects/<URL 編碼的 repo>` 或其底下的路徑，例如設定 `acme/group/myapp` 時寫 `projects/acme%2Fgroup%2Fmyapp`（`%2F` 大小寫皆可）。以下一律**拒絕**：
  - 數字 project id、其他專案、`graphql`
  - placeholder，例：`:fullpath`、`:id`
  - 自帶 `--hostname`
- **L0 唯讀白名單**：端點剛好是 `projects/<編碼 repo>` 或 `projects/<編碼 repo>/pipeline_schedules`，且只帶 `--paginate`、`--include`／`-i`、`--silent`、`--output`、`-X GET`。
- **其他一律 L2**：非 GET 的 `-X`、`-f`／`-F`／`--raw-field`／`--field`／`--form`、`--input`、`-H`、`--placeholder`、不在白名單的端點。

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
