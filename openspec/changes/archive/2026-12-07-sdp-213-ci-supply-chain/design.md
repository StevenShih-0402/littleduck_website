# Design：sdp-213-ci-supply-chain

## Context

動機見 proposal.md。現況（2026-12-06，`main` 為 6afa1de）：

| 位置 | 映像（全部只有 tag） |
|------|------|
| `.woodpecker/ci-backend.yaml` | `postgres:16`（service、wait-postgres）、`golang:1.26-alpine`、`securego/gosec:2.21.4`、`docker:27.5.1-cli`、`aquasec/trivy:0.58.1` |
| `.woodpecker/ci-frontend.yaml` | `node:24-alpine`、`docker:27.5.1-cli`、`aquasec/trivy:0.58.1` |
| `.woodpecker/cd-*-staging.yaml` | `docker:27.5.1-cli`、`aquasec/trivy:0.58.1`、`alpine:3.21`、`appleboy/drone-scp:1.6.14`、`appleboy/drone-ssh:1.8.0`、`curlimages/curl:8.11.1` |
| `.woodpecker/cd-*-production.yaml` | `alpine:3.21`、`appleboy/drone-scp:1.6.14`、`appleboy/drone-ssh:1.8.0`、`curlimages/curl:8.11.1` |
| `backend/Dockerfile` | `golang:1.26-alpine`、`alpine:3.21` |
| `frontend/Dockerfile` | `node:24-alpine`（三個階段） |
| `backend/docker-compose{,.prod,.staging}.yml` | `postgres:16`；api 以 `${LITTLEDUCK_API_IMAGE}` 帶入 |
| `deploy/web/docker-compose.*.yml` | 只有 `${LITTLEDUCK_WEB_IMAGE}` |
| `deploy/woodpecker/docker-compose.yml` | `woodpeckerci/woodpecker-server:v3.20.1`、`woodpecker-agent:v3.20.1` |
| `deploy/drone/docker-compose.yml` | Drone 2.26.0（SDP-215 會刪除） |

其他現況：

- Trivy 參數 `--quiet --severity CRITICAL,HIGH --exit-code 1 --ignorefile <端>/.trivyignore`，CI 與 CD Staging 共 4 處。
- `frontend/package-lock.json` 中 `hasInstallScript` 的套件只有 `node_modules/fsevents`（2.3.3，optional、dev，只在 macOS 安裝）。`package.json` 沒有 `pre*`／`post*` 腳本。
- `frontend/Dockerfile` deps 階段只複製 `package.json`、`package-lock.json`，所以沒有複製 `.npmrc` 的話設定不會在映像建置時生效。
- Woodpecker `WOODPECKER_MAX_WORKFLOWS=1`；repo Trusted 只開 volumes（對 cron 事件同樣適用）。`verify-commit-status.sh` 只看 `ci/woodpecker/push/*`，cron 回報的 status 不會影響 Production 部署判斷。
- 寫入限制 hook：後端 Agent 只能寫 `backend/` 與變更目錄，前端 Agent 只能寫 `frontend/` 與變更目錄；本次大部分檔案在 repo 根目錄。

## Goals / Non-Goals

**Goals：**

- CI、CD、compose、Dockerfile 用到的第三方映像全部以 digest 釘選，並由 CI 守住這條規則。
- 依賴（Go 模組、npm、Docker 基底映像、compose 映像）有 Dependabot 自動開 PR。
- 映像掃描只擋「已有修正版本」的 CRITICAL／HIGH，另有每週排程掃描抓到部署後才揭露的弱點。
- 後端 CI 有 govulncheck；前端 `npm ci` 不執行 install script。

**Non-Goals：**

- 本 repo 自己建的 `littleduck-api`、`littleduck-web` 改以 digest 部署（決策 2）。
- `.woodpecker/` 內 digest 的自動更新（Dependabot 不支援 Woodpecker 設定檔；決策 3）。
- 排程掃描失敗的主動通知（Email／Slack）；本次以 Woodpecker 介面與 GitHub commit status 呈現。
- `deploy/drone/`、本機測試腳本（`deploy/edge/test-*.sh`）與文件範例中的映像。
- 映像簽章驗證（cosign）、SBOM 產出。

## Decisions

### 決策 1：digest 寫法為 `name:tag@sha256:<digest>`

保留 tag：人看得懂版本，Dependabot 也靠 tag 判斷版本線，並會同時更新 tag 與 digest。只寫 `name@sha256:` 會讓 Dependabot 無法判斷要升到哪一版。

- digest 取 **multi-arch index** 的 digest（`docker buildx imagetools inspect <name:tag> --format '{{.Manifest.Digest}}'`，或 `docker manifest inspect -v`），不取單一平台的 manifest，避免 agent 主機架構不同時拉不到。
- 同一個 `name:tag` 在所有檔案中用同一個 digest（例：`golang:1.26-alpine` 在 CI 與 `backend/Dockerfile` 一致，govulncheck 判斷標準庫弱點用的 Go 版本才會與實際建置相同）。
- 替代方案：只換成 digest（不留 tag）。不採用，理由如上。

### 決策 2：自家映像不改 digest

`backend/docker-compose.{prod,staging}.yml`、`deploy/web/docker-compose.*.yml` 的 api／web 由 CD 以 `image.txt` 帶入 `<version>-<sha>`。這個 tag 由本 repo 的 CD 產生、對應單一 commit，Production 重新部署時要從 GHCR 查 digest，等於還是信任 tag。改用 digest 需要調整 `image-ref.sh`、bundle 與 `remote-deploy.sh`，屬於部署流程變更，不在本次範圍。`check-image-digests.sh` 對 `image: ${...}` 形式的變數引用放行。

### 決策 3：`.woodpecker/` 的 digest 靠 CI 檢查守住、人工更新

Dependabot 的 docker 生態只讀 Dockerfile 與 Kubernetes／Helm YAML，docker-compose 生態只讀 compose 檔，不讀 `.woodpecker/*.yaml`。處理方式：

- 新增 `deploy/ci/check-image-digests.sh [檔案…]`（POSIX sh，只用 `grep`／`sed`／`awk`）：預設檢查 `.woodpecker/*.yaml`、`backend/Dockerfile`、`frontend/Dockerfile`、`backend/docker-compose*.yml`、`deploy/web/docker-compose*.yml`、`deploy/woodpecker/docker-compose.yml`。
  - 抓 `image:` 行與 Dockerfile 的 `FROM` 行；`FROM <前一階段名稱>`、`FROM scratch`、`image: ${…}` 放行。
  - 其餘沒有 `@sha256:` 加 64 位十六進位的就列出「檔案:行號: 映像」並 exit 1；全部合格印 `OK: N 個映像皆已釘選 digest` 並 exit 0。
- `ci-backend` 第一步新增 `image-digests`（`alpine` 映像，同樣釘 digest），執行上述腳本。兩條 CI 每個 PR 都會跑，放在後端即可涵蓋整個 repo。
- `docs/cicd.md` 新增「映像 digest 更新」：Dependabot 開出 Dockerfile 的基底映像 PR 時，同一個 PR 內把 `.woodpecker/` 中相同 `name:tag` 的 digest 一起換掉；工具映像（trivy、gosec、drone-scp 等）每季或有安全公告時手動更新，附取 digest 的指令。
- 替代方案：改用 Renovate（支援 Woodpecker）。不採用：issue 指定 Dependabot，且 Renovate 需要另裝 GitHub App；寫進 Risks 當作後續選項。

### 決策 4：Dependabot 設定

`.github/dependabot.yml`（version 2）：

| package-ecosystem | directories | 備註 |
|------|------|------|
| `gomod` | `/backend` | |
| `npm` | `/frontend` | |
| `docker` | `/backend`、`/frontend` | Dockerfile 基底映像 |
| `docker-compose` | `/backend`、`/deploy/woodpecker` | `postgres`、Woodpecker server／agent |

- 每個生態 `schedule.interval: weekly`、`day: monday`、`timezone: Asia/Taipei`；`open-pull-requests-limit: 5`。
- `groups`：每個生態把 `minor`、`patch` 合成一組（`update-types: [minor, patch]`），major 單獨開 PR，減少 PR 數量。
- commit message 前綴 `chore(deps)`；labels 用 `dependencies`（GitHub 會自動建立）。
- `postgres` 的 major 升級（16 → 17）會改資料目錄格式，`ignore` 掉 `postgres` 的 `version-update:semver-major`，`golang` 同理不需要（Go 小版本由 `1.26` 決定，major 不會變）。`node` 的 major（24 → 26）也 `ignore` semver-major，改由另開 issue 升級（比照 SDP-164）。
- Dependabot PR 不經 `/ship-issue`，由 user 看 CI 結果後自行合併；這點寫進 `docs/cicd.md`。

### 決策 5：Trivy 升級、`--ignore-unfixed`、排程掃描

- **版本**：由後端 Agent 在實作時查 Aqua 官方 GitHub release，取最新的正式版本（不得為 0.69.4、0.69.5、0.69.6），並確認 Docker Hub 的 `aquasec/trivy:<版本>` 與 `ghcr.io/aquasecurity/trivy:<版本>` 的 index digest 相同後才釘選；版本與確認方式記入 `handoff.md`。4 處 CI／CD 與 2 個排程 workflow 用同一個 `aquasec/trivy:<版本>@sha256:…`。
- **參數**：全部改為 `trivy image --quiet --severity CRITICAL,HIGH --ignore-unfixed --exit-code 1 --ignorefile <端>/.trivyignore <映像>`。`--ignore-unfixed` 讓「上游還沒有修正版本」的弱點不擋 CI；有修正版本的照樣擋。
- **排程掃描**：新增兩個 workflow，前後端各自成功或失敗、互不影響（一個 workflow 內前一步失敗會中止後續步驟）：
  - `.woodpecker/scan-backend.yaml`：`when: - event: cron, cron: weekly-scan`；步驟 build（`docker build -t littleduck-api:scan-${CI_PIPELINE_NUMBER} backend`）、trivy（參數同上）、cleanup（`when.status: [success, failure]`）。
  - `.woodpecker/scan-frontend.yaml`：同上，映像 `littleduck-web:scan-${CI_PIPELINE_NUMBER}`、`frontend`。
  - 以 cron 名稱過濾，日後其他 cron（例：SDP-212 的備份排程）不會觸發掃描。
  - 掃的是 `main` 當下建出的映像：與 Staging 上線的映像同一份程式，基底映像也由 digest 固定，所以結果等同掃描已上線映像；Production 落後 Staging 時以 Staging 為準。不從 GHCR 拉映像，避免 cron 事件需要 `ghcr_token`。
  - 失敗時在 Woodpecker 介面與 `main` HEAD 的 commit status（`ci/woodpecker/cron/scan-*`）呈現；不影響 `verify-commit-status.sh`（只看 `push/*`）與 branch protection（只要求 `pr/*`）。
  - cron 本身在 Woodpecker 端建立（名稱 `weekly-scan`、分支 `main`、每週一台北 03:00，換算 UTC 為週日 19:00），列為 `[OPS:post]`，因為 workflow 檔要先合併到 `main` 才會被 cron 讀到。

### 決策 6：govulncheck

- `ci-backend` 在 `gosec` 之後新增 `govulncheck` 步驟：映像同 go-vet 的 `golang:1.26-alpine@sha256:…`，共用 `GOMODCACHE`；指令 `go install golang.org/x/vuln/cmd/govulncheck@<固定版本>` 後執行 `govulncheck ./...`。版本由後端 Agent 取當下最新正式版並記入 `handoff.md`（`go install` 會經 Go checksum database 驗證，固定版本即可重現）。
- 只回報「程式實際呼叫得到」的弱點；有任何一筆就 exit 3，步驟失敗。
- 實作時先在本機跑一次；有發現就升級對應模組（`go get <模組>@<修正版>` + `go mod tidy`）或升級 `golang` 映像 digest（標準庫弱點），不加例外。真的無法修時停下回報，不在 CI 加忽略參數。
- `CLAUDE.md`「檢查指令」後端「相依套件弱點」由「—」改為 `go run golang.org/x/vuln/cmd/govulncheck@<同一版本> ./...`。

### 決策 7：GitHub Dependabot alerts 與 security updates 列為 `[OPS:post]`

SDP-190 把它列為手動項目，但 service-ops 網關已支援這兩個端點（讀取為 L0、`PUT` 為 L2），可以走核准流程，不必 user 手動點。放在合併後：`dependabot.yml` 進 `main` 後一起生效，驗證時也能順便確認第一批 Dependabot PR。完成後在 SDP-190 留言註明此手動項目由 SDP-213 執行。

### 決策 8：`ignore-scripts=true` 與白名單

- `frontend/.npmrc`：`ignore-scripts=true`，上方註解說明目的與白名單做法。
- npm 沒有原生的「允許清單」。需要 install script 的套件出現時，做法是在 `npm ci` 之後明確執行 `npm rebuild <套件>`（CI、Dockerfile、本機說明三處同步），並在 `.npmrc` 註解登記「套件、理由、確認日期」。目前唯一有 install script 的 `fsevents` 只在 macOS 安裝、已附預編譯檔，不需要登記。
- `ignore-scripts` 也會略過 `npm run <x>` 的 `pre<x>`／`post<x>` 鉤子；目前沒有這類腳本，`docs/cicd.md` 註明日後不要新增，改把步驟寫進腳本本身。
- `frontend/Dockerfile` deps 階段改為 `COPY package.json package-lock.json .npmrc ./`；build 階段 `COPY . .` 已會帶入。

### 決策 9：寫入範圍與任務分派

本次 fullstack 只有 `[BE]`、`[FE]` 兩種開發任務：

- `[FE]`：`frontend/.npmrc`、`frontend/Dockerfile`。
- `[BE]`：`backend/` 內的檔案，**以及 repo 根目錄的 `.woodpecker/`、`.github/`、`deploy/`、`docs/`、`CLAUDE.md`**（比照 SDP-183、SDP-168、SDP-181 由後端負責 CI／部署檔）。
- 這些根目錄路徑在後端 Agent 的寫入限制之外。派工前需要主對話與 user 決定放寬方式（列為待確認問題），建議：在主 checkout 的 `CLAUDE.md`「## agent-team 設定」把後端子目錄暫時改為 `backend/、.woodpecker/、.github/、deploy/、docs/、CLAUDE.md`（hook 支援多路徑），本 issue 合併後改回；這個暫時修改不 commit。

### 順序

`[BE]` 全部先做（`frontend/Dockerfile` 與 `.woodpecker/` 的 `node:24-alpine` digest 要一致，所以 `[BE]` 任務 1.1 先決定好 digest 寫進 `handoff.md`），`[FE]` 依該 digest 改 `frontend/Dockerfile`。`check-image-digests.sh` 在 `[FE]` 做完前會因 `frontend/Dockerfile` 未釘選而失敗，所以後端 Agent 驗證時以參數只檢查自己改的檔案，不帶參數的整體檢查與完整的 `ci-backend` exec 留到 `[FE]` 任務 3.2。

## 資料流

```mermaid
flowchart LR
    %% 宣告區
    subgraph Sources["依賴來源"]
        Registry[("映像 registry")]
        GoProxy[("Go 模組")]
        NpmReg[("npm registry")]
    end
    subgraph Repo["repo 釘選點"]
        Pinned("name:tag@sha256")
        GoSum("go.sum")
        NpmLock("package-lock + .npmrc")
    end
    subgraph Gates["檢查關卡"]
        DigestCheck{"全部有 digest？"}
        Govuln{"govulncheck 通過？"}
        Trivy{"有可修的 CRITICAL／HIGH？"}
    end
    Dependabot("Dependabot 每週 PR")
    WeeklyScan("weekly-scan cron")
    Merge(["可合併／可部署"])
    Blocked(["CI 或排程失敗"])

    %% 連線區
    Registry --> Pinned
    GoProxy --> GoSum
    NpmReg --> NpmLock
    Dependabot -.-> Pinned
    Dependabot -.-> GoSum
    Dependabot -.-> NpmLock
    Pinned ==> DigestCheck
    GoSum ==> Govuln
    NpmLock --> Trivy
    DigestCheck == "是" ==> Govuln
    DigestCheck -- "否" --> Blocked
    Govuln == "是" ==> Trivy
    Govuln -- "否" --> Blocked
    Trivy == "否" ==> Merge
    Trivy -- "是" --> Blocked
    WeeklyScan --> Trivy
```

- `npm audit` 照舊在 `ci-frontend`；前端沒有 govulncheck，圖中 npm 依賴直接進映像掃描。
- 依據：`.woodpecker/ci-backend.yaml`、`.woodpecker/ci-frontend.yaml`、`.woodpecker/scan-*.yaml`（新）、`.github/dependabot.yml`（新）。

## 互動時序

本次沒有前後端 API 互動，改畫 Dependabot、GitHub、Woodpecker 之間的互動（PR 檢查與每週排程）。

```mermaid
sequenceDiagram
    participant DB as Dependabot
    participant GH as GitHub
    participant WP as Woodpecker
    participant User as user

    Note over DB,User: 依賴更新
    DB->>GH: 開 PR（每週、分組）
    GH->>WP: pull_request webhook
    WP->>WP: ci-backend：digest、govulncheck、trivy
    WP->>WP: ci-frontend：npm ci（不跑 script）、trivy
    WP-->>GH: ci/woodpecker/pr/* status
    User->>GH: 看 status 後合併
    GH->>WP: push webhook（CD Staging）

    Note over DB,User: 每週排程
    WP->>WP: weekly-scan 觸發 scan-backend、scan-frontend
    WP-->>GH: ci/woodpecker/cron/* status
    WP-->>User: 失敗顯示在 Woodpecker 介面
```

- 依據：`docs/cicd.md`「觸發規則」、`deploy/ci/verify-commit-status.sh`（只看 `push/*`）。

## 執行驗證觀察點

本次不改執行期程式，觀察點以「檢查實際生效」為主。指令在 worktree 根目錄執行；CLI 映像與參數沿用 `docs/cicd.md`「在本機跑 CI」。

1. `sh deploy/ci/check-image-digests.sh` → 結束碼 0，輸出 `OK:` 開頭，列出的映像數與 Context 表一致（不含 drone）
2. `docker inspect --format '{{.Config.Image}}' "$(docker compose -f backend/docker-compose.yml -p "ld-check-$(basename "$PWD")" ps -q postgres)"` → 以 `postgres:16@sha256:` 開頭（在 CLAUDE.md 的後端啟動之後執行）
3. `(cd frontend && npm config get ignore-scripts)` → `true`
4. `(cd backend && go run golang.org/x/vuln/cmd/govulncheck@<handoff.md 記錄的版本> ./...)` → 結束碼 0，輸出含 `No vulnerabilities found`
5. `docker run --rm -v "$PWD:$PWD" -w "$PWD" woodpeckerci/woodpecker-cli:v3.20.1 lint .woodpecker/` → 沒有 error（8 個 workflow）
6. `woodpecker-cli exec --repo-trusted-volumes --pipeline-event pull_request .woodpecker/ci-backend.yaml`（容器版，參數見 `docs/cicd.md`）→ 成功，記錄中依序出現 `image-digests`、`govulncheck` 步驟，trivy 指令含 `--ignore-unfixed`
7. 同上執行 `.woodpecker/ci-frontend.yaml` → 成功，install 步驟記錄沒有執行任何 install script（不出現 `> node-gyp`、`postinstall` 字樣）
8. `woodpecker-cli exec --repo-trusted-volumes --pipeline-event cron <cron 名稱參數，見 tasks 2.6> .woodpecker/scan-backend.yaml` → 成功，trivy 掃描 `littleduck-api:scan-*`

跑完依 `docs/cicd.md` 把 `.gomodcache`、`frontend/node_modules` 的擁有者改回來。

## 變異測試目標

- `deploy/ci/check-image-digests.sh`：本次唯一的判斷邏輯（哪些行算未釘選、哪些放行），寫錯會讓未釘選的映像靜默通過。對應任務 2.1。
- 本專案尚未設定變異測試指令（CLAUDE.md「變異測試」），integrator 會記為略過；任務 2.1 的測試腳本另以「暫時讓判斷一律通過時測試要失敗」人工驗證一次。

## Risks / Trade-offs

- [`.woodpecker/` 的 digest 會逐漸過期，工具映像的修正不會自動進來] → 決策 3 的文件程序；排程掃描只掃產出的映像，不掃工具映像。後續可評估 Renovate。
- [Dockerfile 的 `golang`／`node` digest 由 Dependabot 更新，CI 內同名映像未同步，govulncheck 與實際建置的 Go 版本不同] → 文件要求同一 PR 一起換；`check-image-digests.sh` 只檢查有無 digest，不檢查一致性（一致性檢查留作後續）。
- [`--ignore-unfixed` 讓沒有修正的高風險弱點不再擋 CI，風險變得不可見] → 排程掃描每週跑；`docs/cicd.md` 註明可在本機不加此參數掃一次查看全貌。
- [Trivy 新版的判斷可能讓現有映像突然失敗] → 實作時本機先跑；有修正版本的弱點以升級基底映像 digest 解決，沒有修正版本的已被 `--ignore-unfixed` 放行。
- [govulncheck 現在就有發現] → 決策 6，升級依賴；無法修時停下回報。
- [Dependabot PR 量大、與 `/ship-issue` 的 worktree 流程衝突] → 分組、每週、上限 5；Dependabot PR 不走 `/ship-issue`。
- [Woodpecker cron 建立要用 `woodpecker-cli repo cron add`，網關對 `repo cron` 不補 repo 範圍、一律 L2] → 維運 Agent 以 L2 計畫處理；網關不接受時改由 user 在 Woodpecker 介面（repo 設定 → Crons）手動建立。
- [`postgres:16` 釘 digest 後，主機下次部署拉到的是 digest 指定的版本] → 目前每次部署本來就 `pull` 最新的 `postgres:16`，釘選取當下 `postgres:16` 的 digest，行為相同；之後由 Dependabot 更新。

## Migration Plan

1. PR 上 CI 用的就是新的 `.woodpecker/`（同 repo 分支），CI 全綠即驗證 digest、govulncheck、Trivy 新版可用。
2. 合併後 CD Staging 用新 Trivy 掃描並部署；Production 照舊由 user Deploy。
3. `[OPS:post]`：建立 `weekly-scan` cron 並手動觸發一次（`woodpecker-cli` 或介面的「Run now」）確認兩個 scan workflow 成功；打開 Dependabot alerts 與 security updates，確認 `.github/dependabot.yml` 被 GitHub 讀取（Insights → Dependency graph → Dependabot 無錯誤）與第一批 PR。
4. 回滾：revert 本 PR 即可；cron 留著也不會觸發任何 workflow（沒有 `when.cron` 符合的檔案），可再刪除。

## 部署備註

不需要新的環境變數或 CI secret。排程 workflow 不使用任何 secret。
