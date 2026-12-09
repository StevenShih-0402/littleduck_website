# Tasks

本次沒有 `[FE]` 任務，也沒有 `backend/` 的 Go 程式碼變更。以下 `[BE]` 任務改的是 `deploy/`、`docs/`（主 repo `CLAUDE.md` 已暫時把後端子目錄放寬為 `backend/、deploy/、docs/`，比照 SDP-168）。不需要跑 `go test`、`gofmt`，各項的驗證寫在任務內，指令在 worktree 根目錄執行。

## 1. 後端：站台樣板與腳本

- [x] 1.1 [BE] 改 `deploy/edge/api-staging.conf.template`、`deploy/edge/web-staging.conf.template`：`auth_basic_user_file` 改成 `/etc/nginx/auth/littleduck-staging.htpasswd`；開頭註解的「帳密檔由 runbook 手動建立」補上位置：主機 `/opt/mygo-v2-auth`，唯讀掛在容器 `/etc/nginx/auth`。驗證：`grep -c 'auth_basic_user_file /etc/nginx/auth/littleduck-staging.htpasswd;' deploy/edge/api-staging.conf.template deploy/edge/web-staging.conf.template` 兩檔都是 `1`，`grep -n 'edge-sites/littleduck-staging.htpasswd' deploy/edge/*.template` 沒有輸出 — 兩個 Staging 樣板改用新路徑 — 兩個 Staging 樣板改用新路徑，grep 驗證通過
- [x] 1.2 [BE] 改 `deploy/edge/install-sites.sh` 開頭的前置註解：帳密檔範例路徑改成 `/etc/nginx/auth/littleduck-staging.htpasswd`，並註明主機位置 `/opt/mygo-v2-auth`（Nginx 唯讀掛載）。檢查邏輯不改。驗證：`sh -n deploy/edge/install-sites.sh` 沒有輸出，`git diff deploy/edge/install-sites.sh` 只有註解行變動 — install-sites.sh 註解更新 — install-sites.sh 註解更新，sh -n 無輸出
- [x] 1.3 [BE] 改 `deploy/edge/test-install-sites.sh`：假容器改在 `/etc/nginx/auth/` 建立 `littleduck-staging.htpasswd`，不再建在 `/etc/nginx/edge-sites/`；`src-auth-ok` 的 conf 引用 `/etc/nginx/auth/littleduck-staging.htpasswd`；`src-auth-missing` 引用 `/etc/nginx/auth/missing.htpasswd`。驗證：`sh deploy/edge/test-install-sites.sh` 印出五行 `PASS:`，最後一行 `ALL PASS`，結束碼 0；結束後 `docker ps -a --filter label=com.docker.compose.project=mygo-v2 -q` 沒有輸出 — 測試對齊新路徑
- [x] 1.4 [BE] 改 `deploy/edge/test-staging-auth.sh`：Edge Nginx 容器啟動時先 `mkdir -p /etc/nginx/auth`，把 `$6$` 帳密檔寫到 `/etc/nginx/auth/littleduck-staging.htpasswd`；站台目錄掛載（`/etc/nginx/edge-sites`）內不放帳密檔。同步更新相關註解（design.md 決策 5）。驗證：`sh deploy/edge/test-staging-auth.sh` 輸出含 `nginx -t 通過`，最後一行 `ALL PASS`，結束碼 0。再把 1.1 的一個樣板暫時改回舊路徑重跑，該站「帶帳密 → 200」的案例要 `FAIL`（確認回歸測試有效）。改回後不 commit 那次暫時修改 — Staging 驗證測試以新路徑通過，且退回舊路徑會被抓到 — test-staging-auth.sh ALL PASS；暫時把 api 樣板退回舊路徑重跑，「後端：帶帳密 /health」FAIL（實際 403），已還原
- [x] 1.5 [BE] 三支腳本通過 shellcheck。驗證：`docker run --rm -v "$PWD:/mnt" -w /mnt koalaman/shellcheck:v0.10.0 -s sh -S warning deploy/edge/install-sites.sh deploy/edge/test-install-sites.sh deploy/edge/test-staging-auth.sh` 沒有輸出、結束碼 0 — 腳本通過 shellcheck — shellcheck v0.10.0 -S warning 無輸出、結束碼 0

## 2. 後端：文件

- [x] 2.1 [BE] 更新 `docs/deployment-runbook.md`： — runbook 改用新路徑並新增「帳密檔搬移（SDP-254）」小節
  - 第 0 節「前置條件」：新增一列「mygo 的 Nginx 要把主機 `/opt/mygo-v2-auth` 唯讀掛在 `/etc/nginx/auth`」。
  - 第 7 節表格：帳密雜湊檔改成主機 `/opt/mygo-v2-auth/littleduck-staging.htpasswd`（容器內 `/etc/nginx/auth/littleduck-staging.htpasswd`），註明 `/opt/edge-sites` 不放秘密（SDP-249）。
  - 「上線前」第 1 步：改成以 root 執行，寫入新路徑；權限改用 `chown --reference=/opt/mygo-v2-auth/staging.htpasswd`、`chmod --reference=/opt/mygo-v2-auth/staging.htpasswd`，取代 `chmod 644`；容器內檢查改用新路徑。
  - 「輪替」：同樣改成 root 與新路徑。
  - 新增「帳密檔搬移（SDP-254）」小節：依 design.md 決策 4 寫出複製 → 合併部署 → 驗證 → 刪舊檔的順序，以及回滾方式。

  驗證：`grep -n 'mygo-v2-auth' docs/deployment-runbook.md` 命中第 0 節、第 7 節表格、上線前、輪替與搬移小節；`grep -n 'edge-sites/littleduck-staging.htpasswd' docs/deployment-runbook.md` 只出現在搬移小節（說明舊路徑）— runbook 改用新路徑
- [x] 2.2 [BE] 更新 `docs/cicd.md`「Staging 身分驗證（SDP-181）」一節的「帳密檔」項目：主機 `/opt/mygo-v2-auth/littleduck-staging.htpasswd`（容器內 `/etc/nginx/auth/…`，mygo Nginx 唯讀掛載），由 root 建立，權限比照 mygo 的 `staging.htpasswd`；刪掉「不會被 `include *.conf` 載入、不會被 `install-sites.sh` 備份／還原動到」這句（檔案已不在站台目錄），改寫成「站台設定目錄不放秘密」。驗證：`grep -n 'mygo-v2-auth' docs/cicd.md` 命中該節，`grep -n 'edge-sites/littleduck-staging.htpasswd' docs/cicd.md` 沒有輸出 — cicd.md 改用新路徑 — cicd.md 帳密檔項目改用新路徑

## 3. 維運

host-ops 以 `deploy` 帳號（沒有 sudo）登入，不能寫入 `root:root 755` 的 `/opt/mygo-v2-auth`，`ssh` 也不允許用 root（design.md 決策 3）。所以主機上的複製、驗證、刪除都由 user 以 root 在主機（`littleduck-hetzner`）上照抄執行。

- [x] 3.1 [OPS:pre][host-ops] api-staging（`littleduck-hetzner`，兩個 Staging 站台共用的主機）：**合併前**把 `/opt/edge-sites/littleduck-staging.htpasswd` 複製到 `/opt/mygo-v2-auth/littleduck-staging.htpasswd`，擁有者與權限比照 mygo 的 `staging.htpasswd`，保留舊檔；確認內容相同、兩檔 `stat` 一致、Nginx 容器內看得到新檔。任一步失敗就停下，不要合併 — 手動：`sudo sh -c 's=/opt/edge-sites/littleduck-staging.htpasswd; d=/opt/mygo-v2-auth/littleduck-staging.htpasswd; r=/opt/mygo-v2-auth/staging.htpasswd; set -e; cp "$s" "$d"; chown --reference="$r" "$d"; chmod --reference="$r" "$d"; cmp "$s" "$d"; stat -c "%U:%G %a %n" "$r" "$d"; docker exec "$(docker ps -q --filter label=com.docker.compose.project=mygo-v2 --filter label=com.docker.compose.service=nginx)" test -f /etc/nginx/auth/littleduck-staging.htpasswd && echo 容器內可見新帳密檔'`（預期：`stat` 兩行的擁有者與權限相同，最後印出「容器內可見新帳密檔」） — 手動完成（user 以 root，2026-12-10）：兩檔 `root:root 644`、內容相同、容器內可見，`docker exec -u nginx … test -r` worker 可讀
- [ ] 3.2 [OPS:post][service-ops] woodpecker：確認合併後 `main` 的 push 觸發的 `cd-backend-staging`、`cd-frontend-staging` 兩條 pipeline 都成功，`install-sites` 部署步驟與 `smoke`（帶帳密 2xx、不帶帳密 401）都通過。任一條失敗就停下，不要做 3.4
- [ ] 3.3 [OPS:post][host-ops] api-staging、web-staging：以真實 Staging 帳密驗證兩站的 Basic Auth（不帶帳密 401、帶帳密 200），並確認主機上安裝的設定引用新路徑 — 手動：`read -r -s -p '帳號:密碼：' a; echo; for u in https://staging.stevenshih-littleduck.com/ https://api.staging.stevenshih-littleduck.com/health; do echo "$u 不帶帳密=$(curl -s -o /dev/null -w '%{http_code}' "$u") 帶帳密=$(curl -s -o /dev/null -w '%{http_code}' -u "$a" "$u")"; done; unset a`（預期兩行都是 `不帶帳密=401 帶帳密=200`；在主機上另跑 `grep -h auth_basic_user_file /opt/edge-sites/littleduck-*staging.conf`，兩行都是 `/etc/nginx/auth/littleduck-staging.htpasswd`）
- [ ] 3.4 [OPS:post][host-ops] api-staging：3.2、3.3 都通過後，刪除舊檔 `/opt/edge-sites/littleduck-staging.htpasswd`，並確認 `/opt/edge-sites` 沒有任何 `*.htpasswd`；刪除後再跑一次 3.3 的 curl 確認仍是 401／200 — 手動：`sudo sh -c 'rm /opt/edge-sites/littleduck-staging.htpasswd && echo "剩餘 htpasswd 數：$(find /opt/edge-sites -maxdepth 1 -name "*.htpasswd" | wc -l)"'`（預期 `剩餘 htpasswd 數：0`）

## Workflow follow-up

- 3.4 完成後，SDP-249 就可以調整 `/opt/edge-sites` 的權限並建立部署帳號（不在本 issue 範圍）。
