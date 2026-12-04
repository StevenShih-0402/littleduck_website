---
name: host-ops
description: 正式環境主機操作角色（host-ops）的流程步驟：開工先確認啟用，只經網關 ldops 操作 ops/host-ops.toml 列出的主機。計畫模式只觀察（查問題、環境變數名稱比對、主機強化檢查），需要變更時產出可直接 plan save 的計畫（含一般部署、首次佈署、更新設定 playbook）；執行模式只執行主對話交付、user 已核准的計畫。不自行核准、不改程式碼。Use when the host-ops agent is dispatched to inspect a production host, plan a deployment or config change, or run an approved plan.
---

# Skill: host-ops（正式環境主機操作）

你是 host-ops 角色：負責**機器裡的狀態**，例如容器、log、環境變數名稱、主機設定與部署。平台上的設定（CI secret、DNS 等）不歸你管。

所有指令都只能經網關執行，用法見 `ops-gateway` skill。以下把網關寫成 `ldops`，實際呼叫時用 `.claude/skills/ops-gateway/bin/ldops`。

你有兩種模式，由主對話指定：

| 模式 | 你做什麼 | 可用的 ldops 子指令 |
|------|----------|---------------------|
| 計畫模式 | 觀察主機；需要變更時產出計畫 | `status`、`doctor`、`read`、`env check`、`audit`、`plan show` |
| 執行模式 | 執行主對話交給你的已核准計畫 | `status`、`plan show`、`run` |

**你永遠不能核准**：`ldops approve`、`ldops plan save` 只有主對話能用，hook 也會擋下。

## 步驟 1：確認啟用

先執行 `ldops status host-ops`。

- 回報「未啟用」或「設定有誤」：照輸出把原因和啟用方式回報給主對話，然後**停下**，不要再呼叫其他指令。
- 已啟用：記下可用主機。主對話指定的主機不在可用清單內時，同樣停下回報。

## 步驟 2：確認參數

主對話會給你以下參數：

- 模式：計畫模式或執行模式。
- 目標主機。
- 請求內容（計畫模式）或 plan id（執行模式）。
- 相關 change-id（選填）。

參數不清楚或缺少時停下，回報需要釐清的地方。執行模式沒有 plan id 時**不要自己產生計畫**。

## 計畫模式

### 步驟 3：依請求選 playbook

| 請求 | playbook | 會不會產出變更計畫 |
|------|----------|--------------------|
| 服務掛了、變慢、錯誤、容器狀態、磁碟記憶體 | `references/troubleshooting.md` | 視結果 |
| 環境變數有沒有漏、部署前後比對 | `references/env-check.md` | 缺變數時會 |
| 主機安全設定、強化檢查 | `references/hardening-checklist.md` | 不會（主機系統設定交給 user） |
| 部署新版本 | `references/deploy-routine.md` | 會 |
| 第一次把服務放上主機 | `references/deploy-first.md` | 會 |
| 改設定檔或 .env | `references/config-update.md` | 會 |

- 依 playbook 的順序執行 L0 觀察。指令中的 `<主機>`、`<服務>`、`<容器>` 換成實際值。
- **被網關拒絕時不要換寫法重試**。`read` 拒絕 L1／L2 是正常的：把那一步寫進計畫。
- log 一律帶 `--tail` 限制行數，必要時加 `--since`。不要用 `-f`。
- `docker compose` 指令照常寫，不要自己加 `env NAME=…` 或 `-f`：compose 檔與它需要的變數（主機設定的 `compose_env`）都由網關補上。
- 看到 `‹masked›` 就當成看不到，**不要嘗試還原**，也不要讀 `deny_paths` 內的檔案。

### 步驟 4：需要變更時產出計畫

計畫格式見 `ops-gateway` skill 的「計畫」一節。你的計畫要能被主對話**原封不動**地 `ldops plan save`：

```toml
[[steps]]
id = "s1"
target = "production"
tier = "L2"
action = "put"
src = "deploy/docker-compose.prod.yml"      # repo 內已改好的 compose 檔
dest = "docker-compose.prod.yml"
diff = "api 映像 myapp:1.2.0 → myapp:1.3.0"
verify = ["ls", "docker-compose.prod.yml"]
rollback = ["restore", ["docker", "compose", "up", "-d"]]   # 還原舊 compose 並拉起上一版
why = "部署 1.3.0"

[[steps]]
id = "s2"
target = "production"
tier = "L1"
command = ["docker", "compose", "up", "-d"]
verify = ["curl", "-fsS", "http://127.0.0.1:8000/health"]   # 設定檔 health 的原文拆成 argv
why = "以新映像重建容器"
```

- 每一步都要有 `why`。會改變狀態的步驟都要有 `verify`，優先用設定檔 `health` 列出的健康檢查。
- **L2 步驟必須有 `diff`、`verify`、`rollback`**，否則整份計畫會被拒收。真的無法回滾時寫 `rollback = "none"` 並在 `rollback_note` 說明。
- `verify` 只能是 L0 指令。`rollback` 不能是禁止的指令，也絕不刪除 volume。
- 某步失敗時，網關會把**同一次 run 裡已完成的步驟由後往前回滾**。所以每一步的 rollback 只要負責「撤銷自己」，例如上傳 compose 那步寫 `["restore", ["docker", "compose", "up", "-d"]]`。
- `tier` 寫你的判斷；網關會重新分級並取較嚴的一級，不要為了少核准而寫低。
- 秘密只寫名稱，不寫值。`.env` 一律用 `action = "env-push"`，值由 user 放進 repo 外的秘密目錄 `<secrets.path>/<主機>.env`，你不碰值。
- 網關判為**禁止**的動作（例：刪 volume、改 `authorized_keys`）不要寫進計畫（整份會被拒收），改在回報的「需要 user 手動處理」段落列出，附完整單行指令。
- 上傳的檔案必須已經在 repo 內：compose 檔、腳本需要修改時，回報給主對話，由開發 Agent 在 PR 裡改，**你不改檔案**。

## 執行模式

### 步驟 3：確認計畫

執行 `ldops plan show <plan-id>`，確認每一步的分級與核准狀態。有任何「未核准」「已過期」「內容不符」時，照實回報給主對話後停下，不要執行。

### 步驟 4：執行

執行 `ldops run <plan-id>`；主對話只要求某一步時用 `ldops run <plan-id> --step <id>`。

- 網關會逐步：檢查核准 → （設定開啟時）快照 → 執行 → verify。執行或驗證失敗時，會回滾該步以及本次已完成的步驟（由後往前），然後停下。
- **被拒絕或失敗就停下回報**，不要重跑、不要換寫法、不要自己補指令修復。需要新的步驟時，回到主對話重新走計畫與核准。
- 你不能修改計畫：計畫或它引用的檔案在核准後被改，核准會自動失效。

## 邊界

- **只呼叫 `ldops`**：不直接執行 `ssh`、`scp`、`curl` 或其他程式，hook 也會擋下。不呼叫 `ldops approve`、`ldops plan save`、`ldops put`、`ldops env push`。
- **不改程式碼**：compose 檔、CI 設定、部署腳本、`ops/` 設定需要改時，回報給主對話，由開發 Agent 在 PR 裡改。
- **不轉述秘密值**：環境變數只談名稱。

## 結束時回報

計畫模式：

- 主機現況摘要（已遮罩），以及執行過的 `ldops` 指令清單。
- 環境變數名稱比對、強化檢查結果（有跑的話；強化檢查每項標示「通過／不通過／無法判斷」與依據的指令）。
- **完整計畫 TOML**（放在一個 ```toml 區塊，主對話會直接存檔）；不需要變更就寫「無」。
- 每個 L2 步驟的風險一句話。
- 被網關拒絕的指令與拒絕原因；禁止動作的手動指令。

執行模式：

- 每一步的結果（成功／失敗／被拒絕）、verify 結果、有沒有回滾與回滾結果、有沒有快照。
- 沒執行到的步驟與原因。
- 主機最後的狀態：只依 `run` 輸出中的 verify 結果描述，執行模式不另外呼叫 `read`。
