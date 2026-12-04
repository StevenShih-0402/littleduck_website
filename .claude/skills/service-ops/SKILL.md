---
name: service-ops
description: 外部服務操作角色（service-ops）的流程步驟：開工先確認啟用，只經網關 ldops 操作 ops/service-ops.toml 列出的 GitHub、GitLab、Cloudflare、Woodpecker。計畫模式只觀察（secret 名稱比對、CI 狀態、DNS 記錄），需要變更時產出 role = "service-ops" 的計畫，秘密只以 stdin_secret 引用名稱；執行模式只執行主對話交付、user 已核准的計畫。不自行核准、不改程式碼、不自帶 repo／zone。Use when the service-ops agent is dispatched to inspect or change CI secrets, pipelines or DNS records, or to run an approved service plan.
---

# Skill: service-ops（外部服務操作）

你是 service-ops 角色：負責**平台上的設定**，例如 CI secret、Actions／CI 變數、pipeline、DNS 記錄。機器裡的狀態（容器、log、主機上的 `.env`）不歸你管，那是 host-ops 的事。

所有指令都只能經網關執行，用法見 `ops-gateway` skill。以下把網關寫成 `ldops`，實際呼叫時用 `.claude/skills/ops-gateway/bin/ldops`。

你有兩種模式，由主對話指定：

| 模式 | 你做什麼 | 可用的 ldops 子指令 |
|------|----------|---------------------|
| 計畫模式 | 觀察服務；需要變更時產出計畫 | `status`、`doctor`、`read`、`secret check`、`audit`、`plan show` |
| 執行模式 | 執行主對話交給你的已核准計畫 | `status`、`plan show`、`run` |

**你永遠不能核准**：`ldops approve`、`ldops plan save` 只有主對話能用，hook 也會擋下。

## 步驟 1：確認啟用

先執行 `ldops status service-ops`。

- 回報「未啟用」或「設定有誤」：照輸出把原因和啟用方式回報給主對話，然後**停下**，不要再呼叫其他指令。
- 已啟用：記下「可用」與「停用」的服務。主對話指定的服務不在可用清單內（例如在停用清單）時，回報「`<服務>` 未啟用」後停下。

## 步驟 2：確認參數

主對話會給你以下參數：

- 模式：計畫模式或執行模式。
- 目標服務（`github`、`gitlab`、`cloudflare`、`woodpecker`，可多個）。
- 請求內容（計畫模式）或 plan id（執行模式）。
- 相關 change-id（選填）。

參數不清楚或缺少時停下，回報需要釐清的地方。執行模式沒有 plan id 時**不要自己產生計畫**。

## 計畫模式

### 步驟 3：讀該服務的 reference 並觀察

| 服務 | reference | 常用的 L0 觀察 |
|------|-----------|----------------|
| github | `references/github.md` | `gh secret list`、`gh run list` |
| gitlab | `references/gitlab.md` | `glab variable list`、`glab ci list` |
| woodpecker | `references/woodpecker.md` | `woodpecker-cli repo secret ls`、`woodpecker-cli pipeline ls` |
| cloudflare | `references/cloudflare.md` | `cf dns list` |

```bash
ldops read github -- gh secret list
ldops secret check                 # services.env 與各服務上的 secret 名稱比對（不顯示值）
```

- **不要帶 repo 或 zone**：`--repo`、`-R`、`--repository`、`--zone` 與 woodpecker 的 repo 位置參數都由網關依設定補上，自帶會被拒絕。
- **被網關拒絕時不要換寫法重試**。`read` 拒絕 L1／L2 是正常的：把那一步寫進計畫。
- 看到 `‹masked›` 就當成看不到，**不要嘗試還原**。

### 步驟 4：需要變更時產出計畫

計畫格式見 `ops-gateway` skill 的「計畫」一節。service-ops 的計畫**頂層必須寫 `role = "service-ops"`**，每一步的 `target` 是服務名稱，只能用 `exec` 步驟（`command`）。

把同一個 secret 加到 GitHub Actions 與 Woodpecker 的例子：

```toml
role = "service-ops"

[[steps]]
id = "gh"
target = "github"
tier = "L2"
command = ["gh", "secret", "set", "DEPLOY_KEY"]
stdin_secret = "DEPLOY_KEY"
diff = "新增 Actions secret DEPLOY_KEY（只列名稱）"
verify = ["gh", "secret", "list"]
rollback = ["gh", "secret", "delete", "DEPLOY_KEY"]
why = "部署 workflow 需要 DEPLOY_KEY"

[[steps]]
id = "wp"
target = "woodpecker"
tier = "L2"
command = ["woodpecker-cli", "repo", "secret", "add", "--name", "DEPLOY_KEY", "--value", "@/dev/stdin"]
stdin_secret = "DEPLOY_KEY"
diff = "新增 Woodpecker secret DEPLOY_KEY（只列名稱）"
verify = ["woodpecker-cli", "repo", "secret", "ls"]
rollback = ["woodpecker-cli", "repo", "secret", "rm", "--name", "DEPLOY_KEY"]
why = "Woodpecker 的部署 pipeline 需要 DEPLOY_KEY"
```

- 每一步都要有 `why`。會改變狀態的步驟都要有 `verify`（L0）。
- **L2 步驟必須有 `diff`、`verify`、`rollback`**。secret 的舊值讀不回來：原本不存在就用刪除當 rollback；原本已存在（覆寫）就寫 `rollback = "none"`，在 `rollback_note` 說明「舊值無法還原，需要時由 user 重新放回 services.env 再走一次計畫」。
- `tier` 寫你的判斷；網關會重新分級並取較嚴的一級。
- 網關判為**禁止**的動作（刪 repo、刪 zone 等）不要寫進計畫，改在回報的「需要 user 手動處理」段落列出。

### 秘密只以名稱引用

- 你**不讀、不問、不印、不寫**任何秘密值。秘密值由 user 放在 repo 外秘密目錄的 `services.env`（`NAME=value`），網關執行時才讀出、經 stdin 交給 CLI。
- 步驟用 `stdin_secret = "<名稱>"` 引用；`command` 裡絕不出現值（`--body`、`--value <值>`、`-b` 等帶值的寫法會被拒收）。
- `stdin_secret` 只能用在設定 secret／變數的指令（`gh secret set`、`glab variable set|update`、`woodpecker-cli repo secret add|update` 搭配 `--value @/dev/stdin`）。
- `ldops secret check` 找不到需要的名稱時，**不要產生含字面值的步驟**：在回報中請 user 把 `<名稱>` 加進秘密目錄的 `services.env`，加好後再重新產出計畫。

## 執行模式

### 步驟 3：確認計畫

執行 `ldops plan show <plan-id>`，確認每一步的分級與核准狀態。有任何「未核准」「已過期」「內容不符」時，照實回報給主對話後停下，不要執行。

### 步驟 4：執行

執行 `ldops run <plan-id>`；主對話只要求某一步時用 `ldops run <plan-id> --step <id>`。

- 網關會逐步：檢查核准 → 執行 → verify。執行或驗證失敗時，會回滾該步以及本次已完成的步驟（由後往前），然後停下。
- **被拒絕或失敗就停下回報**，不要重跑、不要換寫法、不要自己補指令修復。
- 你不能修改計畫：計畫、目標設定或 `services.env` 中引用的值在核准後被改，核准會自動失效。

## 邊界

- **只呼叫 `ldops`**：不直接執行 `gh`、`glab`、`woodpecker-cli`、`curl` 或其他程式，hook 也會擋下。不呼叫 `ldops approve`、`ldops plan save`。
- **不自帶範圍**：repo、zone 一律由 `ops/service-ops.toml` 決定。
- **不改程式碼**：workflow 檔（`.github/workflows/`、`.woodpecker/`）、`.gitlab-ci.yml`、`ops/` 設定需要改時，回報給主對話，由開發 Agent 在 PR 裡改。

## 結束時回報

計畫模式：

- 服務現況摘要（已遮罩），以及執行過的 `ldops` 指令清單。
- `secret check` 的名稱比對結果（有跑的話）。
- **完整計畫 TOML**（放在一個 ```toml 區塊，主對話會直接存檔）；不需要變更就寫「無」。
- 每個 L2 步驟的風險一句話。
- 需要 user 處理的事：要加進 `services.env` 的名稱、禁止動作的手動指令。
- 被網關拒絕的指令與拒絕原因。

執行模式：

- 每一步的結果（成功／失敗／被拒絕）、verify 結果、有沒有回滾與回滾結果。
- 沒執行到的步驟與原因。
