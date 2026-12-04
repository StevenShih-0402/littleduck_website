# 維運 Agent 導入（選用）

> 由 littleduck-skills 的 `install.sh agent-team-ops` 建立。本檔已存在時 installer 不覆寫。

維運 Agent 負責代替你在主機與外部服務之間切換、複製貼上指令。它們**只透過網關 `ldops`** 碰外部系統，網關負責：

- 判斷是否啟用
- 為每個指令分級
- 遮罩輸出
- 留下稽核紀錄

| Agent | 角色 | 負責 | 本版本 |
|-------|------|------|--------|
| Nana | `host-ops` | 正式環境主機：容器狀態、log、環境變數名稱比對、主機強化檢查、Hetzner 主機資訊；經你核准後部署、上傳設定、推送 `.env` | 觀察＋核准後變更 |
| Pokota | `service-ops` | 外部服務的設定：GitHub Actions secret／workflow、GitLab CI/CD 變數／pipeline、Woodpecker secret／pipeline、Cloudflare DNS 記錄 | 觀察＋核准後變更 |

> 讀取（L0）兩個 Agent 都可以直接做。重啟、部署、觸發 pipeline（L1）與改設定、推送 `.env`、設定 secret、改 DNS（L2）一律要**先由你核准**：Agent 先產出計畫，你在 `/ops` 裡核准（L1 整批、L2 逐步），網關才會執行。禁止的操作（刪 volume、關防火牆、刪 repo、刪 zone 等）永遠不執行。兩個角色各自啟用，可以只用其中一個。

## 1. 安裝

不依賴 `agent-team-fullstack`／`agent-team-single-side`，可以單獨安裝，也可以疊在開發 kit 上：

```sh
curl -fsSL https://raw.githubusercontent.com/StevenShih-0402/littleduck-skills/main/install.sh | sh -s -- agent-team-ops
```

裝進專案的檔案：

| 路徑 | 內容 | 重跑 installer 時 |
|------|------|-------------------|
| `.claude/agents/nana.md` | Nana 的 Agent 定義範本（含 `<!-- littleduck-role: host-ops -->`） | 同名檔或同角色標記已存在就略過 |
| `.claude/agents/pokota.md` | Pokota 的 Agent 定義範本（含 `<!-- littleduck-role: service-ops -->`） | 同名檔或同角色標記已存在就略過 |
| `.claude/hooks/guard-ops.sh` | 限制 Nana 與 Pokota 的 Bash 只能呼叫 `ldops` | 已存在就略過 |
| `.claude/commands/ops.md` | `/ops` 總指揮：依目標派給 Nana 或 Pokota，計畫 → 核准 → 執行 | 已存在就略過（升級見第 6 節） |
| `.claude/settings.json` | 範例：`ldops approve` 一律跳出 Claude Code 原生權限提示、禁止改寫狀態目錄 | 已存在就略過（請手動合併，見第 4 節） |
| `.claude/skills/ops-gateway/` | 網關 `bin/ldops`（Python 3.11 以上、只用標準庫） | 每次覆寫更新 |
| `.claude/skills/host-ops/` | Nana 的流程步驟與 playbook（查問題、環境變數比對、強化檢查、一般部署、首次佈署、更新設定） | 每次覆寫更新 |
| `.claude/skills/service-ops/` | Pokota 的流程步驟與各服務的 reference（指令分級、網關補上的範圍、secret 寫法、計畫範例） | 每次覆寫更新 |
| `ops/host-ops.example.toml` | 主機設定檔範例 | 已存在就略過 |
| `ops/service-ops.example.toml` | 外部服務設定檔範例 | 已存在就略過 |
| `docs/ops-agents.md` | 本文件 | 已存在就略過 |

`gin.md`、`replica.md` 可以改名，例如改成 `kuro.md`。只要保留角色標記那一行，重跑 installer 就不會再建一份。

## 2. 三種狀態

| 狀態 | 條件 | 行為 |
|------|------|------|
| 未安裝 | 沒跑 `agent-team-ops` | 沒有 Nana、Pokota |
| 已安裝、未啟用 | 沒有 `ops/<角色>.toml`，或其中 `enabled = false` | Agent 開工第一步跑 `ldops status <角色>`，回報「未啟用」後停下；hook 除了 `ldops status` 全部拒絕 |
| 已啟用 | `ops/<角色>.toml` 存在、內容正確且 `enabled = true` | 只能操作設定檔中 `enabled = true` 的主機或服務 |

`host-ops`（Nana）看 `ops/host-ops.toml`，`service-ops`（Pokota）看 `ops/service-ops.toml`，兩者互不影響。設定檔內容有誤時（例：`ssh` 寫成 `root@203.0.113.5`、`repo` 不是 `owner/name`），一律視為未啟用。

## 3. 啟用

1. **準備 SSH 別名**：在 `~/.ssh/config` 加一段 Host 設定。連線資訊都放在這裡，不寫進 repo：

   ```
   Host prod-app
     HostName <主機 IP 或網域>
     User deploy
     IdentityFile ~/.ssh/ops_ed25519
     IdentitiesOnly yes
   ```

   先確認 `ssh -o BatchMode=yes prod-app true` 能直接連上，不會跳出密碼提示。

2. **建立設定檔**：

   ```sh
   cp ops/host-ops.example.toml ops/host-ops.toml
   ```

   依專案修改：
   - `project`
   - `hosts.<名稱>` 底下的 `ssh`、`app_dir`、`compose_file`、`env_file`、`env_template`、`health`、`read_paths`、`deny_paths`

   最後把最上方的 `enabled` 改成 `true`。設定檔不含秘密，可以進版控。

3. **準備秘密目錄**：`.env` 的值不進 repo。在 repo 外建目錄（路徑寫在設定檔 `[secrets] path`），每台主機放一份完整的 `.env`：

   ```sh
   mkdir -p ~/.config/littleduck/secrets/myapp && chmod 700 ~/.config/littleduck/secrets/myapp
   $EDITOR ~/.config/littleduck/secrets/myapp/production.env
   chmod 600 ~/.config/littleduck/secrets/myapp/production.env
   ```

4. **設定 Hetzner（選填）**：主機有 `[hosts.<名稱>.hetzner]` 時，先在 shell 匯出 `token_env` 指定的環境變數（例：`HCLOUD_TOKEN`），並安裝 `hcloud` CLI。

5. **檢查**：

   ```sh
   .claude/skills/ops-gateway/bin/ldops doctor
   ```

   每一項會顯示 ✓ 或 ✗，有 ✗ 時結束碼非 0。只檢查已啟用主機需要的項目：
   - Python 版本
   - `ssh`、`hcloud` 指令
   - 環境變數是否已設（不顯示值）
   - SSH 能否以 BatchMode 連上，`app_dir` 是否存在
   - 秘密目錄在 repo 外且存在，秘密檔權限是否寬於 600
   - 警告：`bypassPermissions`、`permissions.ask` 缺少 `ldops approve` 規則

6. **試用**：
   - 只看不改：對 Nana 說「看 production 最近 30 分鐘的 api log」或「比對 production 的環境變數」。
   - 要變更：`/ops production 部署 1.3.0`、`/ops production 新增 EXPORT_BUCKET`。

### 啟用 Pokota（外部服務）

1. **準備 CLI 與憑證**：只需要準備要啟用的服務。

   | 服務 | 需要 | 憑證 | token 建議的最小權限 |
   |------|------|------|------------------|
   | GitHub | `gh` | `gh auth login`，或 `token_env` 指定的環境變數 | fine-grained token，只授權這個 repo 的 Secrets（讀寫）、Actions（讀寫）、Metadata（讀） |
   | GitLab | `glab` | `glab auth login`，或 `token_env` | project access token，`api` scope、Maintainer 角色，只限這個專案 |
   | Woodpecker | `woodpecker-cli` | `woodpecker-cli setup`，或 `WOODPECKER_SERVER`／`WOODPECKER_TOKEN`、`token_env` | 個人 token；帳號只需要這個 repo 的管理權限 |
   | Cloudflare | 不需要（網關內建 client） | `token_env` 必填 | API token，只授權這個 zone 的 `Zone:Read`、`DNS:Edit` |

2. **建立設定檔**：

   ```sh
   cp ops/service-ops.example.toml ops/service-ops.toml
   ```

   依專案修改 `project`，以及每個 `services.<名稱>` 的 `enabled`、`repo`／`zone`、`token_env`，最後把最上方的 `enabled` 改成 `true`。`repo`／`zone` 就是 Pokota 的操作範圍：網關會自動補上，Agent 不能自己改成別的 repo 或 zone。

3. **準備秘密檔**：要讓 Pokota 設定 CI secret 時，把值放在秘密目錄的 `services.env`（所有服務共用一份，格式 `NAME=value`）：

   ```sh
   $EDITOR ~/.config/littleduck/secrets/myapp/services.env
   chmod 600 ~/.config/littleduck/secrets/myapp/services.env
   ```

   計畫只寫名稱（`stdin_secret = "DEPLOY_KEY"`），網關執行時才讀值、經 stdin 交給 CLI，值不會出現在指令參數、輸出、計畫或稽核紀錄。Pokota 回報缺少某個名稱時，由你把它加進這個檔案。

4. **檢查**：`ldops doctor` 會檢查已啟用服務的 CLI（並印出版本）、`token_env` 是否已設、秘密目錄；`ldops secret check` 比對 `services.env` 與各服務上的 secret 名稱。

5. **試用**：
   - 只看不改：對 Pokota 說「比對 GitHub 和 Woodpecker 的 secret」或「看最近的 CI 狀態」。
   - 要變更：`/ops github 新增 DEPLOY_KEY`、`/ops cloudflare 新增測試 TXT 記錄後刪除`。

## 4. 核准流程（`/ops`）

```mermaid
sequenceDiagram
    autonumber
    actor You as 你
    participant Main as 主對話 /ops
    participant Nana as Nana／Pokota
    participant Gw as ldops

    You->>Main: /ops production 部署 1.3.0
    Main->>Nana: 依目標派工（計畫模式）
    Nana->>Gw: 唯讀觀察
    Nana-->>Main: 計畫
    Main->>Gw: plan save
    Main->>You: 核准哪些步驟？
    You-->>Main: L1 整批、L2 逐步
    Main->>Gw: approve
    Note over Main,Gw: Claude Code 再跳一次權限提示
    Main->>Nana: 執行模式＋plan id
    Nana->>Gw: run
    Gw-->>Nana: 結果、驗證、回滾
    Nana-->>Main: 執行報告
    Main-->>You: 回報
```

依據：`.claude/commands/ops.md`、`.claude/skills/ops-gateway/SKILL.md`。

- **依目標派工**：`/ops` 的第一個字是目標。`github`、`gitlab`、`cloudflare`、`woodpecker` 派給 Pokota，其餘當主機派給 Nana。一個請求同時動到主機和外部服務時，拆成兩份計畫依序處理。
- **核准綁定內容**：網關記下每步內容的雜湊。核准之後，只要計畫、上傳的檔案、腳本、秘密檔（含 `services.env` 中被引用的值）、主機或服務設定有任何改動，核准就失效。
- **有效期限**：`approval_ttl_minutes`（預設 30 分鐘）內要執行，過期要重新核准。
- **用過即失效**：同一個核准只能執行一次。
- **失敗就回滾**：某步執行失敗或健康檢查失敗時，網關會回滾這一步，再把同一次執行裡已完成的步驟由後往前回滾，然後停下。
- **快照（選用）**：主機設定 `snapshot_before_l2 = true` 時，第一個 L2 步驟前先建 Hetzner 快照（會產生快照費用，範例預設 `false`）。

### 第二道確認：原生權限提示

`ldops approve` 只能由主對話呼叫，Nana 與 Pokota 都被 hook 擋下。kit 的 `.claude/settings.json` 用 `permissions.ask` 讓每次 `approve` 都再跳一次 **Claude Code 自己的權限提示**，模型無法用自己的判斷取代。如果專案原本就有 `.claude/settings.json`，installer 不會覆寫，請把以下內容合併進去：

```json
{
  "permissions": {
    "ask": [
      "Bash(ldops approve:*)",
      "Bash(.claude/skills/ops-gateway/bin/ldops approve:*)",
      "Bash(./.claude/skills/ops-gateway/bin/ldops approve:*)",
      "Bash(\"$CLAUDE_PROJECT_DIR\"/.claude/skills/ops-gateway/bin/ldops approve:*)"
    ],
    "deny": [
      "Write(~/.local/state/littleduck-ops/**)",
      "Edit(~/.local/state/littleduck-ops/**)"
    ]
  }
}
```

- **不要用 `bypassPermissions` 執行 Claude Code**：這個模式會跳過 ask 規則，核准提示就不會出現。`ldops doctor` 讀到這個設定、或缺少上面的 ask 規則時都會警告。
- `deny` 擋的是用 Write／Edit 工具改寫狀態目錄（計畫與核准紀錄）。主對話仍然可以用 Bash 寫檔，所以核准紀錄的可信度最終建立在「主對話照 `/ops` 的流程走」與稽核紀錄上。每一筆核准都會留在 `audit.jsonl`。

## 5. 分級與稽核

| 分級 | 例子 | 處理 |
|------|------|------|
| L0 讀取 | `docker compose ps`、`docker compose logs --tail N`、`df -h`、`read_paths` 內的 `cat`、設定檔的 `health` | 直接執行 |
| L1 操作 | `docker compose pull`、`restart`、`up -d`、`app_dir` 內的 `mkdir` | 寫進計畫，你整批核准後執行 |
| L2 變更 | 上傳檔案、推送 `.env`、執行腳本，以及所有比對不到規則的指令 | 寫進計畫（必須附差異、驗證、回滾），你逐步核准後執行 |
| 禁止 | `docker compose down -v`、刪除 volume、`mkfs`、`dd`、刪 `app_dir`、改 `authorized_keys`、關防火牆、`curl … \| sh`、`hcloud server delete` | 永遠拒絕，需要時你手動執行 |

外部服務（Pokota）：

| 分級 | 例子 |
|------|------|
| L0 讀取 | `gh secret list`、`gh run list`、`glab variable list`、`woodpecker-cli repo secret ls`、`woodpecker-cli pipeline ls`、`cf dns list` |
| L1 操作 | `gh workflow run`、`gh run rerun`、`glab ci run`、`woodpecker-cli pipeline start` |
| L2 變更 | 設定或刪除 secret／變數、`cf dns create`／`delete`、`gh api`、`glab api`，以及所有比對不到規則的指令 |
| 禁止 | 刪除或封存 repo、`woodpecker-cli pipeline purge`、刪除 Cloudflare zone |

完整規則見 `.claude/skills/ops-gateway/SKILL.md` 與 `.claude/skills/service-ops/references/`。設定檔的 `[policy] extra_l2` 只能把指令調嚴，不提供調鬆的選項；L1 也沒有自動核准的設定。

- **遮罩**：輸出中的密碼、token、JWT、私鑰、URL 帳密、Email 都會換成 `‹masked›`；超過 200 行只留頭尾。推送 `.env` 時只顯示變數名稱的增減，不顯示值；經 `stdin_secret` 送出的值若被 CLI 回顯，也會逐字換成 `‹masked›`。
- **狀態目錄**：`$LITTLEDUCK_OPS_STATE`，未設定時用 `~/.local/state/littleduck-ops/<project>/`，放在 repo 外，權限 700。
  - `audit.jsonl`：每次執行、拒絕、存計畫、核准各一筆，只存輸出的雜湊，不存原始輸出與秘密。查看：`.claude/skills/ops-gateway/bin/ldops audit`，只看某份計畫加 `--run <plan-id>`。
  - `plans/<plan-id>.toml`：存下的計畫。
  - `approvals/<plan-id>.json`：核准紀錄。

## 6. 從唯讀版升級

已經裝過唯讀版（沒有 `/ops`）的專案，重跑 `install.sh agent-team-ops` 時：

- `ops-gateway`、`host-ops` 兩個 skill 會更新成新版。
- 新增 `.claude/commands/ops.md`；目標沒有 `.claude/settings.json` 時也會建立。
- 以下三個檔案已存在就**不會被覆寫**，請手動處理：

| 檔案 | 要做的事 |
|------|----------|
| `.claude/agents/nana.md`（或改名後的檔案） | 照新版範本更新 description 與「開工先讀」「邊界」「結束時回報」三段：加入計畫模式／執行模式、不能核准。流程細節在 skill 裡，舊內文不改也能運作，但描述會過時 |
| `.claude/hooks/guard-ops.sh` | 可直接換成新版。舊版也安全：它本來就放行 `run`、`plan show` 並拒絕 `approve`、`plan save`，只是不檢查 plan id 格式，這部分網關會再檢查 |
| `.claude/settings.json` | 合併第 4 節的 `ask`／`deny` 規則 |

另外，要用 `.env` 推送就需要在設定檔加上 `[secrets]`，並建立秘密目錄（第 3 節）。改完跑一次 `ldops doctor`。

### 從只有 Nana 的版本升級（加入 Pokota）

重跑 `install.sh agent-team-ops` 時：

- 新增 `.claude/agents/pokota.md`、`.claude/skills/service-ops/`、`ops/service-ops.example.toml`；`ops-gateway` skill 更新成新版。
- `.claude/hooks/guard-ops.sh` 不需要更新：它本來就接受 `service-ops` 角色。
- `.claude/settings.json` 不需要更新：`approve` 的 ask 規則不分角色。
- `.claude/commands/ops.md` 已存在就**不會被覆寫**。舊版只會派給 Nana，要讓 `/ops github …` 派給 Pokota，請把它換成新版（`littleduck-skills/agent-team-ops/.claude/commands/ops.md`）；改過的地方再手動合併回去。
- Pokota 在你建立 `ops/service-ops.toml` 前都是未啟用，不影響 Nana。

### 升級既有 agent-team 專案（讓 `/ship-issue` 自動派維運）

專案同時裝了 `agent-team-fullstack` 或 `agent-team-single-side` 時，重跑**該 kit** 的 installer：

- `issue-architect`、`issue-integrator` 兩個角色 skill 會更新：architect 會寫 `[OPS]` 任務，integrator 不把未勾選的 `[OPS]` 任務當成未完成。
- 以下檔案已存在就**不會被覆寫**，請從 littleduck-skills 的 kit 目錄手動合併：

| 檔案 | 要合併的段落 |
|------|-------------|
| `.claude/commands/ship-issue.md` | 開場的維運 Agent 說明、「停下條件」新增的三列、「退回規則」的「維運步驟失敗不算退回」、第 0 步第 6 點（偵測維運 Agent）、第 2 步派 Hyuse 帶 `ops`、第 5.5 步、7.1 CI 失敗先比對維運任務、第 10.5 步、第 11 步的維運清單與 worktree 提醒、文末「不需要維運的 issue」 |
| `openspec/handoff-template.md` | 階段註解與階段值的 `ops-pre`、`ops-post`，以及「## 維運紀錄」表格 |
| `CLAUDE.md` | 「交接規則」的階段鏈與停下條件、「層層把關」的合併後維運列與說明 |

- **只更新 skill、沒合併 `ship-issue.md` 時**：新版 architect 收不到 `ops` 參數會停下並提示你更新 `ship-issue.md`（或在派工 prompt 補 `ops：未安裝`），不會靜默產出缺維運任務的提案。

## 7. 帳號與主機端建議（由你設定）

網關只能限制 Agent 能下的指令。真正的權限邊界仍是帳號本身：

- **維運專用 SSH 金鑰**：設 passphrase，交給 ssh-agent，與個人金鑰分開。
- **非 root 的 deploy 帳號**：注意加入 `docker` 群組等同 root；要更嚴就改用 rootless Docker，或用 sudoers 只允許特定指令。
- **SSH 限制**：只用金鑰登入、防火牆限制來源 IP、啟用 fail2ban。Nana 的「主機強化檢查」可以幫你確認這些設定。
- **token 最小範圍**：Hetzner token 只給需要的專案；GitHub／GitLab／Cloudflare 的 token 只授權設定檔中的那個 repo 或 zone（建議權限見第 3 節）；各平台開 MFA。
- **網關的範圍限定不是權限邊界**：網關會補上 repo／zone 並拒絕自帶範圍，但 `gh api`、`glab api` 仍可指定任意路徑（列為 L2、逐步核准）。token 本身只授權單一 repo／zone，才是真正的限制。
- **不要用 `bypassPermissions` 執行 Claude Code**：核准流程依賴 Claude Code 的權限提示（見第 4 節）。
- **AI 工具本身的權限**：專案若註冊了 docker MCP，它等同拿到本機 docker（接近 root）。維運 Agent 不使用任何 MCP 碰正式環境；請檢討是否還需要它。

## 8. 停用與移除

- 暫停：把 `ops/host-ops.toml` 或 `ops/service-ops.toml` 的 `enabled` 改成 `false`；只暫停某個服務就改該服務的 `enabled`。
- 移除：刪除 `.claude/agents/nana.md`、`.claude/agents/pokota.md`、`.claude/hooks/guard-ops.sh`、`.claude/commands/ops.md`、`ops/`，以及 `.claude/settings.json` 中的 `ldops` 規則。狀態目錄可以留著，裡面是稽核紀錄、計畫與核准紀錄（過期後自然無效）。

## 9. 與 `/ship-issue` 整合

同時裝了 agent-team kit 時，`/ship-issue` 會在需要維運的 issue 中自動派 Pokota 或 Nana，你只在核准維運步驟時介入。沒裝維運 kit 的專案流程完全不變。

| 時機 | `/ship-issue` 步驟 | 任務標記 | 例子 |
|------|-------------------|----------|------|
| PR 前審查通過後、開 PR 之前 | 第 5.5 步 | `[OPS:pre]` | CI 需要的 secret、CI 變數（PR 一開就會跑 CI） |
| 合併之後 | 第 10.5 步 | `[OPS:post]` | 主機 `.env` 新變數、部署與健康檢查、DNS 記錄 |

- **誰決定要不要維運**：`/ship-issue` 第 0 步以 `.claude/agents/` 的角色標記判斷是否安裝、以 `ldops status` 判斷是否啟用，傳給 architect；architect 依 issue 內容在 `tasks.md` 最後一章寫 `[OPS:<pre|post>][<service-ops|host-ops>]` 任務。
- **你在哪裡被問**：每一份維運計畫照第 4 節的 `/ops` 流程問你核准（L1 整批、L2 逐步），`ldops approve` 仍會跳原生權限提示。核准後主對話派 Agent 執行，結果記在 `handoff.md` 的「## 維運紀錄」與 `audit.jsonl`。
- **角色未啟用**（已安裝、沒有 `ops/<角色>.toml` 或 `enabled = false`）：任務行會附一條完整的單行指令（秘密值從 stdin 或你的檔案讀入，不會寫進指令）。`[OPS:pre]` 會停下等你手動做完並回覆；`[OPS:post]` 已在合併之後，不停下，列在最終報告。
- **失敗**：網關回滾後 `/ship-issue` 停下，不算退回、不退回開發 Agent。`[OPS:pre]` 失敗時不會開 PR。
- **未安裝**（`.claude/agents/` 沒有任何維運角色標記）：architect 不寫 `[OPS]` 任務，第 5.5、10.5 步跳過；新的環境變數只會寫在 `design.md` 的部署備註，由你自行處理。
- 合併後的維運紀錄只寫在 worktree（分支已合併，不另開 commit），移除 worktree 前先看過；稽核以 `ldops audit --run <plan-id>` 為準。
