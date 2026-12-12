# Design

## Context

- 四條 CD（`.woodpecker/cd-{backend,frontend}-{staging,production}.yaml`）的 scp／ssh 步驟都以 `username: deploy`、`from_secret: deploy_ssh_key` 連主機。Staging 在 `main` 每次 push 都會跑（不看改了哪些路徑），Production 在 deployment 事件跑。
- SDP-249 已在主機建好 `website-deploy` 帳號並安裝它的公鑰（Done）。私鑰由 user 產生，已放進 repo 外的秘密目錄 `~/.config/littleduck/secrets/littleduck/services.env`（多行寫法依 SDP-232）。
- `ops/service-ops.toml` 已啟用 woodpecker（repo `StevenShih-0402/littleduck_website`）。Pokota 只經 `ldops` 操作：新增 secret 是 L2，要 user 核准；值以 `stdin_secret = "<services.env 裡的名稱>"` 引用，指令寫 `woodpecker-cli repo secret add --name … --value @/dev/stdin`，repo 由網關補上。
- 寫入範圍：本次唯一要改的 repo 檔案在 `docs/`。CLAUDE.md 的「後端子目錄」目前只有 `backend/`，後端 Agent 的寫入 hook 會擋 `docs/`（見決策 4）。

## Goals / Non-Goals

**Goals:**
- Woodpecker 有 `website_deploy_ssh_key`，事件與 plugin 限定和 `deploy_ssh_key` 相同。
- 文件記下新 secret、過渡期兩者並存，以及接手的 issue。
- CD 全程不中斷。

**Non-Goals:**
- 不改 `.woodpecker/*`（`from_secret`、`username`）：SDP-251。
- 不刪 `deploy_ssh_key`、不刪主機 `deploy` 帳號：SDP-253。
- 不驗證新私鑰能否登入主機（CD 要到 SDP-251 才會用到它），見「風險」。

## 資料流

```mermaid
flowchart LR
    %% 宣告區
    subgraph Local["user 本機"]
        ServicesEnv[("services.env")]
        Ldops("ldops 網關")
    end
    subgraph Woodpecker["Woodpecker repo secret"]
        OldSecret[("deploy_ssh_key")]
        NewSecret[("website_deploy_ssh_key")]
    end
    subgraph Pipeline["CD 流水線"]
        ScpSsh("drone-scp／drone-ssh 步驟")
        Commands("commands 步驟")
        PrBuild("PR 建置")
    end
    subgraph Host["共用主機"]
        DeployUser(["deploy 帳號"])
        WebsiteUser(["website-deploy 帳號"])
    end

    %% 連線區
    ServicesEnv -- "stdin_secret" --> Ldops
    Ldops -- "secret add，本次新增" --> NewSecret
    OldSecret -- "現行，SDP-253 刪除" --> ScpSsh
    NewSecret -. "SDP-251 起改用" .-> ScpSsh
    ScpSsh -- "現行" --> DeployUser
    ScpSsh -. "SDP-251 起" .-> WebsiteUser
    NewSecret -- "限定 plugin，讀不到" --x Commands
    NewSecret -- "不開 pull_request" --x PrBuild
```

- 實線是本次合併後的狀態；虛線是 SDP-251 合併後才會發生的切換。
- 私鑰只經 stdin 從 `services.env` 送進 Woodpecker，不經過計畫檔、指令參數、輸出與稽核紀錄。

依據：`.woodpecker/cd-*.yaml`、`ops/service-ops.toml`、`.claude/skills/service-ops/SKILL.md`

## 互動時序

本次沒有前後端 API 互動（`openapi.yaml` 為 `paths: {}`），所以不畫前後端時序圖。改畫維運步驟中主對話、Pokota、網關與 Woodpecker 的互動。

```mermaid
sequenceDiagram
    participant User as user
    participant Main as 主對話
    participant Pokota as Pokota
    participant Ldops as ldops
    participant WP as Woodpecker

    Note over Main: PR 前審查通過後（第 5.5 步）
    Main->>Pokota: 派工，計畫模式（任務 2.1）
    Pokota->>Ldops: secret check woodpecker
    Ldops-->>Pokota: 名稱比對，不含值
    Pokota-->>Main: L2 計畫：secret add + verify + rollback
    Main->>Ldops: plan save
    Main->>User: 請核准計畫
    User->>Ldops: approve
    Main->>Pokota: 派工，執行模式
    Pokota->>Ldops: run plan
    Ldops->>WP: repo secret add，值經 stdin
    WP-->>Ldops: 成功
    Ldops->>WP: verify：repo secret ls
    Pokota->>Ldops: secret check woodpecker
    Ldops-->>Pokota: website_deploy_ssh_key 存在
    Pokota-->>Main: 回報結果與 plan id
    Note over Main,WP: 合併後（第 10.5 步，任務 2.2）
    Main->>Pokota: 派工，觀察 Staging CD
    Pokota->>Ldops: pipeline ls／show
    Ldops-->>Pokota: cd-backend-staging、cd-frontend-staging 成功
```

依據：`.claude/commands/ship-issue.md` 第 5.5、10.5 步，`.claude/skills/ops-gateway/SKILL.md`

## Decisions

### 決策 1：新增 `website_deploy_ssh_key`，不覆寫 `deploy_ssh_key`（user 已決定）
- 覆寫的話，覆寫後到 SDP-251 合併前，CD 會用 `website-deploy` 的私鑰登入 `deploy` 帳號而失敗；Staging 在每次 push 到 `main` 都會跑，這段空窗一定會撞到。
- 並存的代價只是多一個 secret，SDP-253 刪除。
- 名稱用小寫加底線，與既有 secret 一致。網關的 `secret check` 對 Woodpecker 不分大小寫比對，`services.env` 裡的名稱用 `WEBSITE_DEPLOY_SSH_KEY` 或 `website_deploy_ssh_key` 都可以；`--name` 一律寫 `website_deploy_ssh_key`。

### 決策 2：新增 secret 放 `[OPS:pre]`
兩者都不影響本 PR 的 CI（`ci-backend`、`ci-frontend` 是 `pull_request` 事件，拿不到部署 secret）。選 `pre` 的理由：
- **文件與實際一致**：合併進 `main` 的文件寫著 `website_deploy_ssh_key` 存在。放 `pre` 的話，合併時 secret 一定已經建好；放 `post` 時萬一維運失敗或 user 沒核准，`main` 上的文件就和 Woodpecker 對不起來。
- **失敗停在合併前**：維運失敗時 PR 還沒合併，可以停下處理，不留下半完成的狀態。
- **解鎖 SDP-251**：SDP-251 要求「合併前先完成 secret」，本 PR 合併時條件已成立，SDP-251 可以直接開工。

另加一項 `[OPS:post]` 觀察：合併後 `main` 的 push 會觸發兩條 Staging CD，它們仍用 `deploy_ssh_key`，成功即證明過渡期 CD 沒有中斷（spec 情境「過渡期 CD 不中斷」）。這一項只讀不改，屬 L0。

### 決策 3：事件與 plugin 限定比照 `deploy_ssh_key`（user 已決定）
`--event push --event deployment --image appleboy/drone-scp --image appleboy/drone-ssh`，不加 `--event pull_request`。Pokota 的計畫要寫出這四個參數，`verify` 用 `woodpecker-cli repo secret ls` 確認事件與映像欄位。

### 決策 4：文件任務由後端 Agent 執行，主對話先放寬寫入範圍
`tasks.md` 只能用 `[BE]`／`[FE]`／`[OPS]` 標記，文件任務需要一個開發 Agent 來做。可行做法：

| 做法 | 說明 |
|------|------|
| A（建議） | 主對話在派 Yasumi 前，把主 repo `CLAUDE.md`「## agent-team 設定」的「後端子目錄」暫時改成 `backend/、docs/`，任務標 `[BE]`；Yasumi 完成後改回 `backend/`。SDP-254（`backend/、deploy/、docs/`）、SDP-168 用過同一做法，hook 支援以「、」列多個路徑 |
| B | 主對話自己改 `docs/` 兩個檔並 WIP commit，不派 Yasumi；`tasks.md` 的 `[BE]` 任務由主對話勾選 |

這是流程設定的決定，列為待確認問題交給主對話（handoff.md）。任務內容不受選擇影響。

## Risks / Trade-offs

- **[私鑰配不上主機的公鑰]** 本次只放進 Woodpecker，配錯要到 SDP-251 合併後的 CD 才會發現。→ 文件（任務 1.2）寫上 user 在本機用同一把私鑰以 `website-deploy` 登入測試的指令；建議 user 在核准 2.1 前先跑一次。這一步需要私鑰，Agent 不做。
- **[多行私鑰被截斷]** `services.env` 存多行值的問題見 SDP-232。→ `ldops` 會在 `plan save` 檢查 `stdin_secret` 名稱存在；值是否完整無法由 Agent 檢查（看不到值），同上靠 user 本機登入測試與 SDP-251 的部署確認。
- **[與 SDP-251 的文件衝突]** SDP-251 也可能改 `docs/cicd.md`、`docs/deployment-runbook.md`。→ 本 issue 改動小、先合併；SDP-251 rebase 時處理。
- **[新 secret 在 SDP-251 前未被使用]** 過渡期多一個沒人用的部署私鑰。→ 限定事件與 plugin，風險與既有 `deploy_ssh_key` 相同。

## Migration Plan

1. 開 PR 前：Pokota 新增 `website_deploy_ssh_key`（2.1，user 核准）。
2. 合併：只有文件，Staging CD 照常用 `deploy_ssh_key` 跑。
3. 合併後：Pokota 確認兩條 Staging CD 成功（2.2）。
4. 之後：SDP-251 改 `.woodpecker/*` 用新 secret；SDP-253 刪 `deploy_ssh_key` 與 `deploy` 帳號。

**回滾**：2.1 的 rollback 是 `woodpecker-cli repo secret rm --name website_deploy_ssh_key`；沒有任何流水線引用它，刪除不影響 CD。文件以 revert 回復。

## 執行驗證觀察點

無。本次只改 `docs/` 與 Woodpecker 的 secret，不改 `backend/`、`frontend/` 的執行期程式碼，把產品跑起來看不到差異；CLAUDE.md 的通用觀察點照跑即可。secret 是否建立、CD 是否不中斷，由維運任務 2.1 的 `ldops secret check` 與 2.2 的 pipeline 狀態確認，記在 `handoff.md` 的「## 維運紀錄」。

文件的靜態檢查寫在任務 1.1、1.2 的驗證欄。

## 變異測試目標

無。本次沒有程式碼變更，沒有權限判斷、狀態機等可做變異測試的邏輯。
