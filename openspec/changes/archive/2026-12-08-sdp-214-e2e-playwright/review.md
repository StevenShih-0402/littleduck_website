# 程式碼審查：sdp-214-e2e-playwright

## 第 1 輪 — PR 前 — 2026-12-06 23:50

- **範圍**：origin/main...HEAD
- **已審到**：84ccc63746dacdce743c8a07b2e1e010622d3a31
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：backend/docker-compose.e2e.yml（命中 `backend/docker-compose*.yml`）

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | FE | reviewer | 中 | 高 | frontend/e2e/comments.spec.mjs:352-357 | 留言 e2e › 開關停用；tasks 3.2 | 「開關停用：訪客看不到留言表單」在 page.goto 後直接 toHaveCount(0)，沒等 /api/v1/features 回應；FeatureGate 載入前回 null，所以 guestbook 閘門壞掉也會通過。文章頁組的 `s.open(page).catch(() => {})` 吞掉展開失敗。Requirement「已公開的留言照常顯示」無對應斷言。建議：斷言前等開關載入、拿掉 .catch、補已公開留言仍可見的斷言 | PR 備註 |
| 2 | FE | reviewer | 中 | 高 | frontend/e2e/comments.spec.mjs:433 | 管理員預覽不因缺 token 停用送出 › 驗證元件區塊標示「停用中・預覽」；tasks 3.2 | `getByText('停用中・預覽').first()` 會被贊助浮動按鈕（sponsor_payment 預設停用）的預覽小標滿足，無法證明 Turnstile 區塊有預覽標示。建議把定位限縮在投書表單內 | PR 備註 |

- **結果**：通過

## 第 1 輪 — PR 中 — 2026-12-08 00:04

- **範圍**：origin/main...HEAD
- **已審到**：d538c2b930ef36f1b6652ae7bfd5c3f71f0ce6ac（收尾 HEAD）
- **審查指令**：
  - PR 中：CI 全綠（Woodpecker pipeline 53，ci-backend、ci-frontend；先前 pipeline 50、51 因 CI 主機磁碟滿被中止，清理後以空 commit 76481a2 重新觸發）；`/code-review high /home/steven/side_projects/littleduck_website/wt/sdp-214-e2e-playwright origin/main...HEAD`；/security-review 已跑（無高信心漏洞，1 項加固建議）；reviewer 評定模式（已派）
- **高風險檔案**：backend/docker-compose.e2e.yml（命中 `backend/docker-compose*.yml`）
- **風險等級**：高 — 命中高風險檔案樣式 `backend/docker-compose*.yml`；非破壞性 API 變更；/security-review 無成立的漏洞

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | FE | /code-review | — | — | frontend/e2e/comments.spec.mjs:56-61 | 留言 e2e › 開關停用 | 開關停用斷言沒等開關載入、.catch 吞錯 | 不成立：與 PR 前第 1 輪 #1 重複 |
| 2 | FE | /code-review | 中 | 中 | frontend/e2e/fixtures.mjs:126-135（未請求 admin 的測試：admin-login.spec.mjs:15、23、36、59；comments.spec.mjs:45、63、127；sponsor.spec.mjs:54、89） | e2e 測試彼此隔離 › 開關還原、重跑穩定 | 「開場先還原」只在 admin fixture 內；上一輪在開關非預設時被硬中斷，下一輪不帶 admin 的測試會吃到殘留狀態而誤判失敗。README 宣稱已處理。建議改 `{ auto: true }` fixture 或 globalSetup | PR 備註 |
| 3 | FE | /code-review | 中 | 高 | frontend/e2e/sponsor.spec.mjs:98 | 管理員預覽不因缺 token 停用送出 › 預覽時缺 token 仍可贊助 | `getByText('停用中・預覽').first()` 先比對到贊助浮動按鈕的 PreviewBadge，證明不了贊助視窗有預覽標示。建議限縮在視窗容器內（comments.spec.mjs:137 部分與 PR 前 #2 重複） | PR 備註 |
| 4 | FE | /code-review | 低 | 中 | frontend/e2e/fixtures.mjs:20-26、96-99 | e2e 測試彼此隔離 › 開關還原 | restore() 只還原手抄的 FEATURE_DEFAULTS，未知 key 略過；後端新增或改預設值時會漏還原 | PR 備註 |
| 5 | FE | /code-review | 低 | 中 | frontend/playwright.config.mjs:23 | e2e 測試環境 › 執行 e2e | `reuseExistingServer: true` 會沿用 3200 埠上未帶測試 site key／API_BASE_URL 的 server，固定失敗 site key 的測試結果不可信 | PR 備註 |
| 6 | BE | /code-review | — | — | backend/docker-compose.e2e.yml:7-9、56-77 | 無 | 兩服務都 build 同一 image | 不成立：只是重複建置的效率問題，tag 衝突無證據，實際多次 up --build 皆成功 |
| 7 | FE | /code-review | 低 | 中 | frontend/e2e/fixtures.mjs:197-200 | CLAUDE.md 檢查指令（豁免只用帶理由單行註解） | fixtures 物件雙重轉型繞過型別比對；對外 test 型別仍完整，影響限於 fixtures 與 E2EFixtures 不一致時抓不到 | PR 備註 |
| 8 | BE | /security-review | 低 | 中 | backend/docker-compose.e2e.yml:58-59、70-71 | 無 | 加固：18090／18091 綁所有網卡，同網段可用公開的 admin/admin1234 登入拋棄式測試環境。建議改 `127.0.0.1:18090:8080`、`127.0.0.1:18091:8080` | PR 備註 |

- **結果**：通過（無退回）

## 第 2 輪 — PR 前 — 2026-12-08 00:23

- **範圍**：c412e43..HEAD（分支在合併隊列時已 rebase 到 main，上一輪 SHA 不再是祖先；c412e43 為 rebase 後、本次修正前的 HEAD）
- **已審到**：46b27fc6e2433704c2090be531d285e36122187d
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：backend/docker-compose.e2e.yml（命中 `backend/docker-compose*.yml`）

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| — | — | — | — | — | — | — | 無發現（db 釘 digest、拿掉 image: ld-e2e-api 符合規格與 design D1） | — |

- **結果**：通過

## 第 2 輪 — PR 中 — 2026-12-08 00:36

- **範圍**：269868f..HEAD（269868f 為第 1 輪收尾 HEAD d538c2b 經合併隊列 rebase 後的對應 commit）
- **已審到**：bade1b8ece867a52a2a3fcfd2fdc1fb2d2c72653（收尾 HEAD）
- **審查指令**：
  - PR 中：CI 全綠（Woodpecker pipeline 82，ci-backend、ci-frontend）；`/code-review high /home/steven/side_projects/littleduck_website/wt/sdp-214-e2e-playwright 269868f..HEAD`；/security-review 已跑（無 HIGH／MEDIUM，僅重提埠綁定加固）；reviewer 評定模式（已派）
- **高風險檔案**：backend/docker-compose.e2e.yml（命中 `backend/docker-compose*.yml`）
- **風險等級**：高 — 命中高風險檔案樣式 `backend/docker-compose*.yml`；非破壞性 API 變更；/security-review 無成立的漏洞

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | 流程紀錄 | /code-review | 低 | 中 | openspec/changes/archive/2026-12-08-sdp-214-e2e-playwright/handoff.md:16-19 | CLAUDE.md 交接規則 | 歸檔目錄 handoff 階段為 pr-checking（重走流程刻意設定），.linear.md 為 archived，兩者不一致；中斷接續者須讀歸檔路徑。建議合併後把階段改回 archived 並註明歸檔已完成 | PR 備註 |
| 2 | BE | /code-review | — | — | backend/docker-compose.e2e.yml:7-8、55-56、67-68 | 無 | 兩服務各自建置、down -v 不清映像 | 不成立：本機效率問題，原本就有 dangling 映像，與 CI 主機磁碟無關；同 PR 中第 1 輪 #6 |
| 3 | BE | /code-review | — | — | backend/docker-compose.e2e.yml:58、70 | 無 | 埠綁所有網卡 | 不成立：與 PR 中第 1 輪 #8 重複 |
| 4 | 歸檔文件 | /code-review | — | — | openspec/changes/archive/2026-12-08-sdp-214-e2e-playwright/design.md:47 | 無 | design D1 未反映 digest 與映像名移除 | 不成立：postgres:16 釘 digest 後仍正確，D1 未提映像名；handoff 為只追加歷史，第 117 行已記修正 |
| 5 | BE | /security-review | — | — | backend/docker-compose.e2e.yml:58、70 | 無 | 埠綁所有網卡加固 | 不成立：與 PR 中第 1 輪 #8 重複；backend/docker-compose.yml 不在本輪範圍 |

- **結果**：通過（無退回）
