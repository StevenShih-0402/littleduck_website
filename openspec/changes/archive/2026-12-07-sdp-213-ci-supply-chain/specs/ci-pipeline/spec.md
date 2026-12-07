## MODIFIED Requirements

### Requirement: 後端 CI 門檻
後端 CI SHALL 依序執行映像 digest 檢查、格式檢查、`go vet`、單元測試、安全掃描、Go 依賴弱點檢查（govulncheck）、映像建置與映像弱點掃描；任一步驟失敗 MUST 讓後端 check 失敗並停止後續步驟。映像弱點掃描 MUST 只擋已有修正版本的 CRITICAL 或 HIGH 弱點。

#### Scenario: 測試失敗
- **WHEN** PR 中有一個 Go 測試失敗
- **THEN** 後端 check 失敗，映像建置與掃描不執行

#### Scenario: 映像有高風險弱點
- **WHEN** 建置出的映像含 CRITICAL 或 HIGH 等級、已有修正版本且未登記於 `backend/.trivyignore` 的弱點
- **THEN** 後端 check 失敗

#### Scenario: 弱點尚無修正版本
- **WHEN** 建置出的映像只含尚無修正版本的 CRITICAL 或 HIGH 弱點
- **THEN** 映像弱點掃描不因此失敗

#### Scenario: 格式不符
- **WHEN** PR 中有未經 `gofmt` 格式化的 Go 檔
- **THEN** 後端 check 失敗，並在記錄中列出該檔案

#### Scenario: Go 依賴有可達弱點
- **WHEN** 後端程式呼叫到某個已知有弱點的 Go 模組或標準庫函式
- **THEN** 後端 check 失敗，記錄列出弱點編號與呼叫路徑，映像建置不執行

#### Scenario: 映像未釘選 digest
- **WHEN** PR 讓任一受檢檔案出現未釘選 digest 的第三方映像
- **THEN** 後端 check 在第一步失敗

### Requirement: 前端 CI 門檻
前端 CI SHALL 依序執行依賴安裝（不執行套件的 install script）、lint、型別檢查、設計同步工具測試、依賴弱點稽核、映像建置（含正式建置 `next build`）與映像弱點掃描；lint 與型別檢查 MUST 在映像建置之前執行；正式建置 MUST 只在映像建置內執行一次；映像弱點掃描 MUST 只擋已有修正版本的 CRITICAL 或 HIGH 弱點；任一步驟失敗 MUST 讓前端 check 失敗。

#### Scenario: 建置失敗
- **WHEN** PR 讓 `npm run build` 失敗
- **THEN** 前端 check 失敗（在映像建置步驟）

#### Scenario: 依賴有高風險弱點
- **WHEN** `npm audit` 回報 high 以上的弱點
- **THEN** 前端 check 失敗

#### Scenario: lint 錯誤
- **WHEN** PR 中有前端檔案違反 ESLint 規則（error 等級）
- **THEN** 前端 check 失敗，記錄中列出違規的檔案與規則，映像建置不執行

#### Scenario: 型別錯誤
- **WHEN** PR 中有前端檔案無法通過型別檢查
- **THEN** 前端 check 失敗，記錄中列出錯誤位置，映像建置不執行

#### Scenario: Dockerfile 壞掉
- **WHEN** PR 讓 `docker build frontend` 失敗
- **THEN** 前端 check 失敗

#### Scenario: 映像有高風險弱點
- **WHEN** 建置出的前端映像含 CRITICAL 或 HIGH 等級、已有修正版本且未登記於 `frontend/.trivyignore` 的弱點
- **THEN** 前端 check 失敗

#### Scenario: next build 只跑一次
- **WHEN** 檢視一次前端 CI 的記錄
- **THEN** `next build` 只出現在映像建置步驟內，沒有另外獨立的建置步驟

#### Scenario: 安裝時不執行套件腳本
- **WHEN** 前端 CI 的依賴安裝步驟執行 `npm ci`
- **THEN** 記錄中沒有任何套件的 install script 被執行
