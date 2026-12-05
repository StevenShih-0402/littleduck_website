---
name: ops-gateway
description: 維運網關 ldops 的使用說明：維運 Agent 碰正式環境與外部服務（GitHub、GitLab、Cloudflare、Woodpecker）的唯一通道，負責啟用判定、指令分級（L0／L1／L2／禁止）、範圍限定、唯讀執行、環境變數與 secret 名稱比對、計畫收件與核准（L1 整批、L2 逐步、雜湊綁定、有效期、用過即失效）、秘密經 stdin 注入、執行與回滾、輸出遮罩與稽核紀錄。Use when a maintenance agent (host-ops or service-ops role) needs to observe or change a host or external service, the main conversation saves or approves an ops plan, or the user asks how ldops classifies, approves, masks or audits commands.
---

# Skill: ops-gateway（維運網關 ldops）

維運 Agent 不直接下指令，**只能呼叫 `ldops`**。這由 hook `guard-ops.sh` 強制：Bash 只放行 `ldops` 的 Agent 子指令，拒絕串接與重導向。

網關會做五件事：

1. 依專案 `ops/<角色>.toml` 判斷是否啟用（`host-ops` 管主機、`service-ops` 管外部服務）。
2. 對指令重新分級；外部服務的 repo、zone 由網關依設定補上。
3. L1／L2 只在 user 核准後執行，且核准綁定步驟內容。
4. 遮罩輸出。
5. 寫稽核紀錄。

安全不靠 Agent 自律。

## 呼叫方式

在專案根目錄執行，以下三種寫法都可以（hook 只認這三種）：

```bash
.claude/skills/ops-gateway/bin/ldops <子指令> …      # 建議
"<專案絕對路徑>"/.claude/skills/ops-gateway/bin/ldops <子指令> …
ldops <子指令> …                                   # 需自行把 bin/ 放進 PATH
```

需要 Python 3.11 以上，只用標準庫。

## 子指令

| 子指令 | 誰用 | 用途 |
|--------|------|------|
| `status <host-ops\|service-ops>` | 全部 | 回報是否啟用、可用與停用的目標；`--check` 只以結束碼回答（hook 使用） |
| `doctor` | 全部 | 只檢查**已啟用**目標需要的條件：Python 版本、`ssh`／`hcloud`、服務的 CLI（`gh`／`glab`／`woodpecker-cli`，印出版本）、環境變數名稱是否已設、SSH 別名能否以 BatchMode 連上、秘密目錄在 repo 外且存在、`bypassPermissions` 與缺少 `ldops approve` ask 規則的警告 |
| `read <主機\|服務> -- <指令…>` | 維運 Agent | 只執行 **L0**。主機指令經 SSH 在 `app_dir` 執行，`docker compose` 會自動套用設定檔的 `compose_file`，並帶入 `compose_env` 的變數，`hcloud server describe` 在本機對設定的 server 執行。服務指令在本機執行，網關補上設定的 repo／zone（自帶就拒絕）；`cf` 由網關內建 client 處理 |
| `env check <主機>` | 維運 Agent | 比對 repo 內 `env_template` 與主機 `env_file` 的**變數名稱**。主機端只回傳名稱，值不離開主機 |
| `plan save <計畫檔>` | **主對話** | 收件檢查（見下方「計畫」），合格才存進狀態目錄並回傳 plan id；不合格整份拒收、列出所有問題 |
| `plan show <plan-id>` | 全部 | 列出每步的分級、做什麼、verify、rollback 與核准狀態 |
| `approve <plan-id> --tier L1` | **主對話** | 整批核准所有 L1 步驟 |
| `approve <plan-id> --step <id>` | **主對話** | 核准單一步驟；**L2 只能這樣逐步核准**。L0（不需要）與禁止步驟不能核准 |
| `run <plan-id> [--step <id>]` | 維運 Agent（執行模式） | 依序執行已核准的步驟；任一步失敗就回滾並停下 |
| `put <plan-id> <step-id>`、`env push <plan-id> <step-id>` | 網關內部 | 只執行一個 action 相符的已核准步驟，和 `run` 走同一條核准檢查 |
| `audit [--role R] [--limit N] [--run <plan-id>]` | 全部 | 印出稽核紀錄；未指定 `--role` 時列出所有已啟用角色；`--run` 只列某份計畫 |
| `secret check [<服務>]` | 維運 Agent | 比對 `services.env` 與各服務上的 secret **名稱**（缺少／只在服務上）；不讀也不顯示任何值。Woodpecker 不分大小寫比對 |

設定檔不存在、`enabled = false` 或內容有誤時，除了 `status` 與 `doctor` 一律拒絕（fail closed）。主機或服務停用、不存在時同樣拒絕。目標名稱是 `github`／`gitlab`／`cloudflare`／`woodpecker` 時屬於 `service-ops`，其餘屬於 `host-ops`（主機不能取這四個名字）。

## 分級

比對的是拆好的 argv，不是字串。比對不到任何規則的指令**一律 L2**。設定檔 `[policy] extra_l2` 只能把指令調嚴，不能調鬆。

`docker compose` 需要的變數（例：compose 檔的 `image: ${APP_IMAGE:?}`）由主機設定的 `compose_env` 提供，**不要**自己寫 `env NAME=… docker compose …`：那樣比對不到規則（L2），網關也不會補 `-f`。

| 分級 | 主機指令（內建規則） | 處理 |
|------|------|------|
| L0 讀取 | `docker compose ps`／`images`、`docker compose logs --tail N`（不可 `-f`）、`docker ps`、`docker stats --no-stream`、`docker inspect --format`（不含 Env 等欄位；設了 `containers` 時只限白名單內的容器）、`docker logs --tail N <容器>`（只在設了 `containers` 且容器在白名單內時；可加 `--since`／`--until`／`-t`，不可 `-f`）、`systemctl status`／`is-active`／`is-enabled`、`journalctl -u <unit> -n N`、`df`、`free`、`uptime`、設定檔 `health` 列出的指令、`ls`／`cat`／`tail` 讀 `read_paths` 內且不在 `deny_paths` 的路徑、`hcloud server describe` | `read` 直接執行；計畫中不需核准 |
| L1 操作 | `docker compose pull`／`restart`／`start`／`up -d`、`app_dir` 內的 `mkdir`、`hcloud server create-image` | 寫進計畫，user 整批核准後由 `run` 執行 |
| L2 變更 | 其餘一切，例：`docker compose down`、`rm`、`chmod`、`systemctl restart`；以及 `put`、`env-push`、`script` 步驟 | 寫進計畫（須有 diff、verify、rollback），user 逐步核准後由 `run` 執行 |
| 禁止 | `docker compose down -v`、刪除 docker volume、`mkfs`、`dd`、刪除 `app_dir` 或其上層、修改 `authorized_keys`、關閉或清空防火牆、`curl … \| sh`、`hcloud server delete`／`rebuild` | 永遠拒絕，由 user 手動執行 |

外部服務的規則表見 `service-ops` skill 的 references，摘要如下：

| 分級 | 外部服務（內建規則） |
|------|------|
| L0 | `gh secret list`／`variable list`／`run list`／`run view`（含 `--log`）／`workflow list`／`workflow view`／`pr list`／`pr view <編號或分支>`、`glab variable list`／`ci list`／`ci get`／`ci trace <job>`／`schedule list`、`gh api`／`glab api` 的唯讀白名單端點（見下方）、`woodpecker-cli repo secret ls`／`show`、`repo show`、`pipeline ls`／`last`／`show`／`ps`、`cf dns list` |
| L1 | `gh workflow run`／`run rerun`／`run cancel`、`glab ci run`／`ci retry`、`woodpecker-cli pipeline start`／`stop` |
| L2 | 設定或刪除 secret／變數、`cf dns create`／`delete`、白名單以外或帶寫入旗標的 `gh api`／`glab api`，以及其他比對不到的指令 |
| 禁止 | `gh`／`glab repo delete`／`archive`、`woodpecker-cli repo rm`／`pipeline purge`、`cf zone delete` |

指令開頭必須是該服務的程式（`gh`、`glab`、`woodpecker-cli`、`cf`），`--repo`、`-R`、`--repository`、`--org`、`--zone` 等範圍參數一律由網關補上，Agent 自帶就拒絕。`gh pr view`／`pr list` 不能帶 PR URL（URL 會自帶 repo），一樣拒絕。

`gh api`／`glab api` 不補範圍，改為檢查端點：

- 端點必須寫出設定的 repo：`repos/<repo>/…`、`projects/<URL 編碼的 repo>/…`。
- 以下一律拒絕：其他 repo、`user`、`graphql`、placeholder（`{owner}`、`:fullpath`）、數字 project id、自帶 `--hostname`。
- 範圍內只有固定白名單端點，且只帶唯讀旗標（`--jq`、`--paginate`、`-X GET` 等）時才是 L0：
  - GitHub：`repos/<repo>`、`…/vulnerability-alerts`、`…/automated-security-fixes`
  - GitLab：`projects/<編碼 repo>`、`…/pipeline_schedules`
- 其餘皆為 L2。完整清單見 service-ops 的 references。

`read` 拒絕 L1／L2 時，把那一步寫進計畫；禁止的動作只能附上給 user 手動執行的完整單行指令。不要換一種寫法重試。

## 計畫

計畫是 TOML，每一步一個 `[[steps]]`。頂層 `role` 決定計畫屬於哪個角色：未寫時為 `host-ops`；外部服務的計畫寫 `role = "service-ops"`。一份計畫只能有一個角色的目標，`plan show`／`approve`／`run` 會依計畫的角色載入設定。

```toml
[[steps]]
id = "s2"                        # 英數、底線、連字號；同一份計畫內不重複
target = "production"            # 已啟用的主機
action = "put"                   # exec（預設）、put、env-push
tier = "L2"                      # Agent 的判斷；網關重新分級後取較嚴的一級
src = "deploy/docker-compose.prod.yml"   # put：專案內的檔案
dest = "docker-compose.prod.yml"         # put：app_dir 內、不在 deny_paths
diff = "新檔：api 服務"           # L2 必填：會改變什麼（秘密只寫名稱）
verify = ["ls", "docker-compose.prod.yml"]   # 必須是 L0；L2 必填
rollback = "restore"             # argv、"restore"（只限 put／env-push）、兩者組成的清單，或 "none"（要加 rollback_note）
why = "首次佈署"
```

| action | 欄位 | 分級 | 執行方式 |
|--------|------|------|----------|
| `exec` | `command`（argv） | 依內建規則 | 經 SSH 在 `app_dir` 執行 |
| `exec` | `script`（專案內路徑）＋ `script_sha256`，選填 `args` | 至少 L2 | 收件與執行時都重算雜湊，不符就拒絕；內容經 stdin 交給 `bash -s` |
| `put` | `src`、`dest` | L2 | 內容經 stdin 上傳；原檔備份為 `<dest>.ldops-bak-<plan-id>` |
| `env-push` | —（來源固定為 `<secrets.path>/<主機>.env`） | L2 | 推到主機 `env_file`（權限 600），原檔同樣備份；**輸出只列變數名稱的增減，不含值** |

上表是 `host-ops`。`service-ops` 只有 `exec` 的 `command`，可加 `stdin_secret`：

```toml
role = "service-ops"

[[steps]]
id = "s1"
target = "github"                          # 已啟用的服務
tier = "L2"
command = ["gh", "secret", "set", "DEPLOY_KEY"]   # 不帶 --repo，網關補上
stdin_secret = "DEPLOY_KEY"                # services.env 裡的名稱；值只經 stdin 送給 gh
diff = "新增 secret DEPLOY_KEY（只列名稱）"
verify = ["gh", "secret", "list"]
rollback = ["gh", "secret", "delete", "DEPLOY_KEY"]
```

- `stdin_secret` 只能用在設定 secret／變數的指令（`gh secret set`、`glab variable set|update`、`woodpecker-cli repo secret add|update` 搭配 `--value @/dev/stdin`）。
- 值從 repo 外的 `<secrets.path>/services.env` 讀出，只在執行當下存在於記憶體：不出現在 argv、輸出（CLI 回顯也會逐字換成 `‹masked›`）、計畫、`plan show` 與稽核紀錄。
- `command` 以字面值傳秘密（`--body`、`-b`、`--env-file`、`--value <值>`，或名稱之後多帶的位置參數，例：`glab variable set <名稱> <值>`）會被拒收；`ldops read` 也一樣拒絕，拒絕訊息不會列出該值。

`plan save` 收件檢查，任一項不合格就整份拒收：TOML 與欄位合法、`role` 已啟用、`target` 是該角色已啟用的主機或服務、沒有禁止步驟、服務指令屬於該服務且沒有自帶範圍、沒有字面秘密值、`stdin_secret` 用在允許的指令且名稱存在於 `services.env`、`put`／`script` 路徑合規、腳本雜湊相符、秘密目錄在 repo 外、L2 有 `diff`／`verify`／`rollback`、`verify` 都是 L0、`rollback` 不是禁止。

## 核准

- 核准紀錄存每步的**內容雜湊**、核准時間、到期時間（`approval_ttl_minutes`，預設 30）與使用時間。
- 雜湊涵蓋：計畫的角色、步驟的所有欄位、目標設定（主機的 `ssh`／`app_dir`／`compose_file`／`env_file`，以及有設定時的 `compose_env`；服務的 repo／zone 與 `token_env`）、步驟引用的檔案內容（腳本、上傳來源、秘密檔），以及 `stdin_secret` 目前值的摘要。其中任一個在核准後被改，核准就失效。
- `run` 在執行某步**之前**把它的核准標為已用：同一核准只能用一次，中斷後要重新核准。
- L1 可以整批核准，L2 只能逐步核准；沒有任何「自動核准」設定。
- `approve` 只能由主對話在 user 同意後呼叫。kit 的 `.claude/settings.json` 以 `permissions.ask` 讓 Claude Code 每次都跳原生權限提示，**不要用 `bypassPermissions`**。

## 執行

`run` 對每一步依序做：

1. 檢查核准，並把核准標為已用。L0 步驟不需要核准。
2. 主機設定 `snapshot_before_l2 = true` 時，在本次執行中該主機的第一個 L2 步驟前，先跑 `hcloud server create-image`。快照失敗就停下。
3. 執行步驟。
4. 執行 `verify`。

步驟本身或 `verify` 失敗時：

1. 先執行該步的 `rollback`。
2. 再把**本次 `run` 已完成的步驟由後往前**逐一回滾。
3. 停下，後面的步驟都不執行。

核准被拒或快照失敗發生在執行之前，只停下，不回滾已完成的步驟。

`rollback` 的寫法：

| 寫法 | 意思 |
|------|------|
| `["docker", "compose", "stop"]` | 執行一個指令 |
| `"restore"` | 還原上傳前的備份；原檔本來不存在時改為刪除新建的檔案（只限 put／env-push） |
| `["restore", ["docker", "compose", "up", "-d"]]` | 依序執行多個動作，例：還原舊 compose 後重新拉起上一版 |
| `"none"` ＋ `rollback_note` | 無法回滾，說明原因 |

回滾只涵蓋同一次 `run`，所以部署類計畫要整份 `run`，不要拆成多次 `--step`。

## 遮罩

所有輸出交給 Agent 前，以下內容都會換成 `‹masked›`：

- 名稱含 `SECRET`、`TOKEN`、`PASS`、`KEY`、`DSN`、`DATABASE_URL` 的變數值
- `Authorization`／`Bearer` 的值、JWT、私鑰區塊
- `ghp_`／`github_pat_`／`glpat-` 等平台 token
- URL 裡的 `帳號:密碼@`、Email
- 設定檔 `[policy] extra_mask_names` 列出的變數值（兩個角色都適用，只能讓遮罩更嚴）
- **只限指令的執行輸出**：IPv4 的最後一段（`203.0.113.‹masked›`）、IPv6 前三組之後的部分。計畫內容、`plan show` 與稽核 argv 保留完整 IP，核准 DNS 變更時才看得到要寫入的值

輸出超過 200 行時只留頭尾各 100 行。**不要嘗試還原遮罩的內容。**

## 稽核紀錄

- 每次執行或拒絕都寫一筆 JSONL 到 `$LITTLEDUCK_OPS_STATE/audit.jsonl`。未設定這個環境變數時，寫到 `~/.local/state/littleduck-ops/<project>/audit.jsonl`。這個位置在 repo 之外，目錄權限 700、檔案權限 600。
- 每筆紀錄的欄位：時間、專案、角色、子指令、目標、argv（已遮罩）、分級、決定（executed／refused／saved／approved）、結束碼、耗時、原始輸出的 SHA-256，以及計畫相關的 `plan_id`、`step_id`、`approval_sha256`。**不存原始輸出與秘密**；上傳內容經 stdin 傳送，不會出現在 argv。
- 計畫與核准也存在同一個狀態目錄：`plans/<plan-id>.toml`、`approvals/<plan-id>.json`。

## 設定檔

設定檔是 `ops/host-ops.toml` 與 `ops/service-ops.toml`，範例見 `ops/*.example.toml`，只放「去哪裡、能做什麼」：

- `ssh` 只能寫 `~/.ssh/config` 的 Host 別名，寫成帳號、IP 或路徑會被拒絕。
- 服務的範圍：`github`／`gitlab`／`woodpecker` 寫 `repo`（`owner/name`），`cloudflare` 寫 `zone`（網域）。
- token 只寫環境變數名稱（`token_env`；`cloudflare` 必填，其餘可用 CLI 的登入狀態）。
- 秘密值放在 `[secrets] path` 指的 repo 外目錄：每台主機一份 `<主機>.env`，外部服務共用一份 `services.env`。
- `project` 決定狀態目錄名稱，只能用小寫英數與連字號。
- 主機的 `compose_env`（選填）：`{ APP_IMAGE = "image.txt" }`，鍵是變數名稱，值是 `app_dir` 內的檔案，檔案內容就是變數值（例：CD 上傳的映像全名）。網關在主機上執行任何 `docker compose` 指令（`read`、計畫步驟、verify、rollback）時，先在主機端讀檔、export 後再執行，值不經過 Agent，也不出現在計畫與稽核紀錄（稽核只記 `APP_IMAGE=<image.txt>`）。檔案讀不到時指令不會執行。名稱不能像秘密，檔案必須在 `app_dir` 內、不在 `deny_paths`。雜湊綁的是「從哪個檔讀」而不是值，所以 Agent 只能**重建現行版本**；換版本請走 CD。
- 主機的 `containers`（選填）：屬於這台主機（這個部署目錄）的容器名稱。設定後 `docker logs --tail N <容器>` 成為 L0，`docker inspect` 只限白名單內的容器；未設定時 `docker logs` 為 L2、`docker inspect` 照舊。設定檔 `health` 列出的指令不受白名單影響。
- `[policy] extra_mask_names`（選填）：額外要遮罩值的變數名稱，例：`["ECPAY_HASH_IV", "ECPAY_MERCHANT_ID"]`。
