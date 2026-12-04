# Reference：Woodpecker（`woodpecker-cli`）

> 依 `woodpecker-cli` 3.20.1 的 `--help` 撰寫，`--value @/dev/stdin` 已以實機對本機假 server 確認。`ldops doctor` 會印出目前安裝的版本；版本差很多時以 `--help` 為準，比對不到的子指令一律 L2。

- 範圍：
  - `repo secret …`：網關在子指令之後補上 `--repository <設定的 repo>`。
  - `pipeline …`、`repo show`：3.x 以**第一個位置參數**指定 repo，網關把設定的 repo 補成第一個位置參數，你只寫之後的參數（例：pipeline 編號）。
  - **不要**自帶 `--repository`／`--repo` 或 repo 位置參數。
- 憑證：server 位址與 token 使用 `woodpecker-cli setup` 的設定或 `WOODPECKER_SERVER`／`WOODPECKER_TOKEN`；設定了 `token_env` 時，網關把該變數的值當成 `WOODPECKER_TOKEN` 傳入。
- 秘密值：`woodpecker-cli` 沒有 stdin 選項，但 `--value @<檔案>` 會讀檔。計畫一律寫 `--value @/dev/stdin` 並搭配 `stdin_secret`。其他 `--value` 寫法一律拒收。
- **名稱大小寫**：Woodpecker 會把 secret 名稱存成小寫（`DEPLOY_KEY` → `deploy_key`），pipeline 裡引用時以 Woodpecker 的規則為準。`ldops secret check` 對 Woodpecker 不分大小寫比對。

## 指令與分級

| argv（網關補範圍前） | 分級 | 說明 |
|------|------|------|
| `["woodpecker-cli", "repo", "secret", "ls"]` | L0 | 只列名稱與事件 |
| `["woodpecker-cli", "repo", "secret", "show", "--name", "<名稱>"]` | L0 | 不含值 |
| `["woodpecker-cli", "repo", "show"]` | L0 | |
| `["woodpecker-cli", "pipeline", "ls"]`、`["woodpecker-cli", "pipeline", "last"]` | L0 | |
| `["woodpecker-cli", "pipeline", "show", "<編號>"]`、`["woodpecker-cli", "pipeline", "ps", "<編號>"]` | L0 | |
| `["woodpecker-cli", "pipeline", "start", "<編號>"]`、`["woodpecker-cli", "pipeline", "stop", "<編號>"]` | L1 | |
| `["woodpecker-cli", "repo", "secret", "add", "--name", "<名稱>", "--value", "@/dev/stdin"]` | L2 | 搭配 `stdin_secret`；可加 `--event push` 等限制 |
| `["woodpecker-cli", "repo", "secret", "update", "--name", "<名稱>", "--value", "@/dev/stdin"]` | L2 | 搭配 `stdin_secret` |
| `["woodpecker-cli", "repo", "secret", "rm", "--name", "<名稱>"]` | L2 | |
| `["woodpecker-cli", "repo", "rm"]`、`["woodpecker-cli", "pipeline", "purge"]` | 禁止 | |

其他子指令（`repo cron`、`admin` 等）網關不補範圍、一律 L2，請盡量不要用。

## 計畫範例：新增 secret

```toml
role = "service-ops"

[[steps]]
id = "s1"
target = "woodpecker"
tier = "L2"
command = ["woodpecker-cli", "repo", "secret", "add", "--name", "DEPLOY_KEY", "--value", "@/dev/stdin", "--event", "push"]
stdin_secret = "DEPLOY_KEY"
diff = "新增 secret deploy_key（push 事件可用，只列名稱）"
verify = ["woodpecker-cli", "repo", "secret", "ls"]
rollback = ["woodpecker-cli", "repo", "secret", "rm", "--name", "DEPLOY_KEY"]
why = "部署 pipeline 需要 DEPLOY_KEY"
```
