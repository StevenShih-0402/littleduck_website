## MODIFIED Requirements

### Requirement: main 推送後產出並推送映像
推送到 `main` 時，CD SHALL 直接建置後端映像（不先重跑 CI 檢查），通過弱點掃描後推送到 GHCR，tag 為 `<version>-<git 短 sha>`、`<version>` 與 `latest`；`<version-sha>` tag MUST 是不可變的部署依據。每個 commit 上線用的映像 MUST 只建置一次。弱點掃描 MUST 只擋已有修正版本的 CRITICAL 或 HIGH 弱點。

#### Scenario: 推送映像
- **WHEN** 一個 commit 合併進 `main`
- **THEN** GHCR 上出現該 commit 對應的三個 tag，且指向同一個 digest

#### Scenario: 映像有高風險弱點
- **WHEN** 映像含 CRITICAL 或 HIGH 等級、已有修正版本且未登記於 `backend/.trivyignore` 的弱點
- **THEN** CD 失敗，映像不推送，Staging 不變

#### Scenario: 弱點尚無修正版本
- **WHEN** 映像只含尚無修正版本的 CRITICAL 或 HIGH 弱點
- **THEN** 掃描不因此失敗，映像照常推送並部署 Staging
