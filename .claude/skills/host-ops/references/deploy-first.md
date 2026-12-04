# Playbook：首次佈署（產出計畫）

把一個新服務第一次放上主機：建目錄 → 上傳 compose → 推送 `.env` → 部署 → 健康檢查。健康檢查失敗時，網關會由後往前回滾整份計畫，主機回到佈署前的樣子。

## 前提（不符就停下回報）

- 主機的 `app_dir` 已存在：網關的每個指令都會先 `cd app_dir`，`ldops doctor` 會檢查。目錄要由 user 建立，因為它在網關可操作的範圍之外。
- compose 檔已經在 repo 內，例：`deploy/docker-compose.prod.yml`。設定檔的 `compose_file` 要和上傳後的檔名一致。
- user 已把完整的 `.env` 放在 repo 外的 `<secrets.path>/<主機>.env`（設定檔 `[secrets]`）。
- 設定檔有 `health` 健康檢查指令。

## 1. 觀察（L0）

```bash
ldops read <主機> -- ls
ldops read <主機> -- docker ps
ldops env check <主機>
```

- `ls` 確認 `app_dir` 裡還沒有 compose 檔。已經有就不是首次佈署，改用 `deploy-routine.md`。
- `docker ps` 確認沒有同名容器、port 沒被占用（看 PORTS 欄）。
- `env check` 在首次佈署時多半回報「讀取失敗」，因為主機上還沒有 `.env`。這是正常的。範本裡的變數名稱，就是秘密檔該有的名稱。

## 2. 計畫

```toml
[[steps]]
id = "s1"
target = "production"
tier = "L1"
command = ["mkdir", "-p", "data"]
why = "建立資料目錄（compose 掛載用）"

[[steps]]
id = "s2"
target = "production"
tier = "L2"
action = "put"
src = "deploy/docker-compose.prod.yml"
dest = "docker-compose.prod.yml"
diff = "新檔：api 服務（myapp:1.0.0，port 8000）"
verify = ["ls", "docker-compose.prod.yml"]
rollback = "restore"
why = "上傳 compose 檔"

[[steps]]
id = "s3"
target = "production"
tier = "L2"
action = "env-push"
diff = "新檔：DATABASE_URL、SECRET_KEY、EXPORT_BUCKET（只列名稱）"
verify = ["docker", "compose", "ps"]
rollback = "restore"
why = "推送 .env"

[[steps]]
id = "s4"
target = "production"
tier = "L1"
command = ["docker", "compose", "up", "-d"]
verify = ["curl", "-fsS", "http://127.0.0.1:8000/health"]
rollback = ["docker", "compose", "down"]
why = "部署並以健康檢查確認"
```

- `verify` 只能用 L0 指令，網關不認得的指令一律算 L2，整份計畫會被拒收。
- `s4` 的 `rollback` 用 `docker compose down`，**不加 `-v`**：容器移除了，volume 留著。網關會拒絕任何刪除 volume 的指令。
- 健康檢查失敗時，回滾順序是：`s4` 的 down → `s3` 還原（刪除新建的 `.env`）→ `s2` 還原（刪除新上傳的 compose）。`s1` 建的目錄沒有 rollback，會留著。

## 3. 回報

除了計畫，另外列出：

- port、volume、對外網址等**需要 user 另外處理**的項目，例：DNS、防火牆開 port。
- 佈署後建議跑的 L0 檢查，例：`docker compose logs --tail 100`。
