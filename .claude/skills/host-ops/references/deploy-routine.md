# Playbook：一般部署（產出計畫）

把已經在跑的服務換成新版本。版本由 repo 內的 compose 檔決定（映像 tag），所以「部署」就是：上傳新 compose → `up -d` → 健康檢查。失敗時還原舊 compose，並重新拉起上一版。

## 1. 觀察（L0）

```bash
ldops read <主機> -- docker compose ps
ldops read <主機> -- docker compose images
ldops read <主機> -- cat docker-compose.prod.yml
ldops read <主機> -- df -h
```

- 記下目前每個服務的映像與 tag，這是 `diff` 的「之前」。
- 磁碟可用空間少於新映像大小的兩倍時，先回報，不要產出計畫。
- 主機上的 compose 和 repo 內的舊版不一致時（有人在主機上手改過），停下回報。直接覆寫會丟掉那些修改。

## 2. 計畫

```toml
[[steps]]
id = "s1"
target = "production"
tier = "L2"
action = "put"
src = "deploy/docker-compose.prod.yml"
dest = "docker-compose.prod.yml"
diff = "api 映像 myapp:1.2.0 → myapp:1.3.0；其餘不變"
verify = ["ls", "docker-compose.prod.yml"]
rollback = ["restore", ["docker", "compose", "up", "-d"]]
why = "換成新版 compose"

[[steps]]
id = "s2"
target = "production"
tier = "L1"
command = ["docker", "compose", "up", "-d"]
verify = ["curl", "-fsS", "http://127.0.0.1:8000/health"]
why = "以新映像重建容器並確認健康"
```

- `up -d` 會自己拉新映像。映像很大、想縮短停機時，可以在 `s1` 之後插一步 `docker compose pull`（L1）。pull 一定要放在上傳新 compose 之後，否則拉到的是舊 tag。
- 健康檢查失敗時，網關先跑 `s2` 的回滾（這步沒有 rollback，略過），再跑 `s1` 的回滾：還原舊 compose 並 `up -d`，回到上一版。
- 備份檔 `docker-compose.prod.yml.ldops-bak-<plan-id>` 會留在主機上。累積太多時，下一份計畫可以列一步 `rm`（L2）清理，但絕不刪 `app_dir` 本身。

## 3. 回報

- 版本差異（之前 → 之後）與預期的停機時間。
- 有 migration 等不可逆步驟時，獨立成一步：用 `script` 或指令加 `rollback = "none"`，並把風險寫清楚。
