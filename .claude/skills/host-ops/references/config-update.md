# Playbook：更新設定（產出計畫）

更新主機上的設定：`.env`（`env-push`）或 `app_dir` 內的設定檔（`put`）。改完只重啟受影響的服務；失敗時還原舊設定，並讓服務回到原本的設定。

## 1. 觀察（L0）

```bash
ldops env check <主機>                         # 改 .env 時
ldops read <主機> -- cat <設定檔>               # 改 app_dir 內的設定檔時（不在 deny_paths 才讀得到）
ldops read <主機> -- docker compose ps
```

- 改 `.env` 時，從 `env check` 確認要新增或移除哪些**名稱**。值由 user 放進 `<secrets.path>/<主機>.env`，你看不到也不轉述。
- 確認哪些服務會讀這份設定。只重啟那些服務，不要整組重啟。
- 重建步驟寫成 `["docker", "compose", "up", "-d", "<服務>"]`（L1）。compose 檔需要的映像變數由主機設定的 `compose_env` 帶入，**不要**加 `env NAME=…` 前綴或 `-f`：那樣會變成 L2，網關也不會補 compose 檔。重建用的是主機目前的映像（`compose_env` 指的檔案），要換版本請走部署流程。

## 2. 計畫

更新 `.env` 的例子：

```toml
[[steps]]
id = "s1"
target = "production"
tier = "L2"
action = "env-push"
diff = "新增 EXPORT_BUCKET；其餘不變（只列名稱）"
verify = ["docker", "compose", "ps"]
rollback = ["restore", ["docker", "compose", "up", "-d", "api"]]
why = "新功能需要 EXPORT_BUCKET"

[[steps]]
id = "s2"
target = "production"
tier = "L1"
command = ["docker", "compose", "up", "-d", "api"]
verify = ["curl", "-fsS", "http://127.0.0.1:8000/health"]
why = "重建 api 讓新變數生效"
```

更新 `app_dir` 內設定檔的例子（以 nginx 為例）：

```toml
[[steps]]
id = "s1"
target = "production"
tier = "L2"
action = "put"
src = "deploy/nginx.conf"
dest = "nginx/nginx.conf"
diff = "client_max_body_size 10m → 25m"
verify = ["ls", "nginx/nginx.conf"]
rollback = ["restore", ["docker", "compose", "restart", "nginx"]]

[[steps]]
id = "s2"
target = "production"
tier = "L1"
command = ["docker", "compose", "restart", "nginx"]
verify = ["curl", "-fsS", "http://127.0.0.1:8000/health"]
```

- 環境變數要**重建容器**（`up -d`）才會生效，`restart` 不會重讀 `.env`。只掛載進容器的設定檔，`restart` 就夠了。
- `.env` 在 `deny_paths` 內，不能用 `put` 上傳，一律用 `env-push`。
- 主機系統設定（`/etc` 底下的 sshd、防火牆等）不在 `app_dir` 內，網關不提供變更，列為「需要 user 手動處理」。

## 3. 回報

- 名稱或設定的差異（不含秘密值）、受影響的服務、預期影響。
