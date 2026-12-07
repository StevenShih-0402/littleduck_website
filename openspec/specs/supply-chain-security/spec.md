# supply-chain-security Specification

## Purpose
定義 littleduck_website 的軟體供應鏈防護：第三方映像以 digest 釘選、依賴由 Dependabot 自動提出更新、前端安裝依賴時不執行套件腳本，以及定期對產出映像做弱點掃描。

## Requirements

### Requirement: 第三方映像以 digest 釘選
CI、CD workflow、Dockerfile 與 compose 檔引用的第三方映像 MUST 以 `name:tag@sha256:<digest>` 釘選。以變數帶入的本 repo 映像（`littleduck-api`、`littleduck-web`）、Dockerfile 引用前一個建置階段，以及 `scratch` 不在此限。後端 CI SHALL 檢查這條規則，有未釘選的映像時 MUST 失敗並列出檔案、行號與映像。

#### Scenario: 新增未釘選的映像
- **WHEN** PR 在 `.woodpecker/` 新增一個 `image: alpine:3.21` 的步驟
- **THEN** 後端 check 失敗，記錄列出該檔案、行號與 `alpine:3.21`

#### Scenario: 全部釘選
- **WHEN** 所有受檢檔案的第三方映像都帶 `@sha256:` digest
- **THEN** digest 檢查通過，並印出已檢查的映像數

#### Scenario: 自家映像以變數帶入
- **WHEN** compose 檔的映像寫成 `${LITTLEDUCK_API_IMAGE:?…}`
- **THEN** digest 檢查不把它視為未釘選

### Requirement: 依賴自動提出更新
repo SHALL 設定 Dependabot，每週對後端 Go 模組、前端 npm 套件、兩個 Dockerfile 的基底映像，以及後端與 CI server 的 compose 映像提出更新 PR；minor 與 patch 更新 SHALL 依生態分組成一個 PR。`postgres` 與 `node` 的 major 版本更新 MUST NOT 自動提出。

#### Scenario: 有新的 patch 版本
- **WHEN** 後端某個 Go 模組釋出新的 patch 版本
- **THEN** Dependabot 在下一次每週檢查時開出含該更新的 gomod 分組 PR，PR 上跑 `ci/woodpecker/pr/*` 兩個 check

#### Scenario: 基底映像更新
- **WHEN** `node:24-alpine` 的 tag 指向新的映像
- **THEN** Dependabot 開 PR 更新 `frontend/Dockerfile` 的 digest

#### Scenario: postgres 有新 major
- **WHEN** `postgres` 釋出 17 以上的新 major 版本
- **THEN** Dependabot 不為它開 PR

### Requirement: 前端安裝依賴時不執行套件腳本
前端在本機、CI 與映像建置執行 `npm ci` 時 MUST NOT 執行任何套件的 install script（`preinstall`、`install`、`postinstall`）。確實需要 install script 的套件 SHALL 以明確的重建步驟個別允許，並登記套件名稱與理由。

#### Scenario: 套件帶 postinstall
- **WHEN** 依賴樹中某個套件宣告了 `postinstall` 腳本
- **THEN** `npm ci` 完成安裝但不執行該腳本

#### Scenario: 設定在映像建置時生效
- **WHEN** 以 `frontend/Dockerfile` 建置映像
- **THEN** 映像內的 `npm ci` 同樣不執行 install script

### Requirement: 每週排程弱點掃描
CI server SHALL 每週以 `main` 的最新程式各建置一次前端與後端映像並做弱點掃描，門檻與 CI 的映像掃描相同；前後端的掃描結果 MUST 各自獨立，一端失敗不影響另一端執行。排程掃描 MUST NOT 推送映像、部署或使用部署用 secret，且 MUST NOT 影響 Production 部署前的建置檢查。

#### Scenario: 部署後揭露的弱點
- **WHEN** 上週已部署的後端映像所含套件，本週公布了已有修正版本的 HIGH 弱點
- **THEN** 本週的後端排程掃描失敗，Woodpecker 與 `main` 的 commit status 顯示失敗；前端排程掃描照常執行

#### Scenario: 排程不部署
- **WHEN** 排程掃描執行完成
- **THEN** GHCR 與 Hetzner 都沒有新的映像或部署，掃描用的映像在結束時被刪除

#### Scenario: 其他排程不觸發掃描
- **WHEN** CI server 上另一個名稱不同的排程觸發
- **THEN** 前後端掃描 workflow 都不執行
