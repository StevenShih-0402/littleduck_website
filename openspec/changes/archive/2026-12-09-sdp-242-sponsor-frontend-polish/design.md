# Design：sdp-242-sponsor-frontend-polish

## Context

動機見 proposal.md。以下是 2026-12-09 在 main（a1966a5）確認的現況：

| # | 位置 | 現況 |
|---|------|------|
| 1 | `frontend/lib/api.js` `request()` | 非 2xx 時 `throw new Error(message)`，不帶狀態碼。`sponsor-result-page.jsx` 的 `catch` 只能設 `queryFailed`，404 與網路錯誤無法區分，於是照輪詢表（2+3+5+5+8+8+10+10 秒，約 51 秒）重查完才顯示「還在確認付款結果」 |
| 2 | `sponsor-result-page.jsx:47`、`:60`、`:74` | `view` 只在 `payment` 為 null 時才會變成 `unknown`；查到 `pending` 且輪詢用完時，`view` 仍是 `pending`，第 60 行的「付款處理中…請稍候」與第 74 行的「請稍後重新整理本頁確認」同時出現 |
| 3 | `sponsor-fab.jsx:46`、`:61` | 導向綠界前 `setSubmitting(true)`，刻意不重設。bfcache 還原時 React 狀態原樣保留：兩顆按鈕 `disabled`，遮罩的 `onClick` 也因 `submitting` 不關閉。Turnstile token 已被建立付款用掉，同樣需要重設 |
| 4 | `admin-sponsor.jsx:66`、`:75` | `startsWith("2026 / 07")` 與小字 `7 月` 寫死。後端 `payment_service.go:152` 以 `now.In(taipeiZone).Format("2006 / 01 / 02")` 寫入 `date` |
| 5 | `admin-sponsor.jsx:51`、`:98` | `save()` 直接 `updateSettings`；金額輸入 `Number(v) \|\| 0`，空白會存成 0。後端 `setting_service.go` 的 `Update()` 只檢查標題與社群連結，對 `sponsor.tiers` 沒有範圍檢查 |
| 6 | `frontend/lib/sponsor.test.mjs` | 只測 `validateSponsorAmount`、`resultView`、`nextPollDelay`；結果頁組合判斷、KPI、檔位檢查都寫在元件內，沒有測試 |

限制：

- 前端是 JS + `checkJs`，不轉 TypeScript；在 `Error` 實例上直接加屬性會被 `tsc` 擋，所以用子類別。
- 單元測試只有 `node --test lib/*.test.mjs`（`npm run test:design`），沒有 React 元件測試框架；可測的判斷都要落在 `lib/*.mjs`。
- ESLint 用 `eslint-config-next`（含 `react-hooks` v7 規則），render 期間呼叫 `new Date()` 可能被 `react-hooks/purity` 擋。

## Goals / Non-Goals

**Goals:**

- 問題 1～5 修正，前端判斷邏輯都落在 `lib/` 純函式並有單元測試。
- 元件只負責取資料、呼叫純函式、渲染。
- 後端 `PUT /api/v1/settings` 擋下超出範圍的檔位金額，前後端訊息一致（user 2026-12-09 決定本次一併做）。

**Non-Goals:**

- 後端除了設定更新的檔位檢查之外不改（不動 model、資料表、付款端點）。
- 不檢查檔位重複金額、說明文字長度或檔位數量。
- 不新增 Playwright e2e 案例（SDP-214 已建立的 e2e 不受影響；本次改動不改既有 e2e 用到的文字與按鈕名稱）。
- 不改結果頁的輪詢間隔與次數、不改設計稿的版面。
- 不改 401 自動登出邏輯。

## Decisions

### D0. 後端：設定更新檢查檔位金額

`backend/internal/service/setting_service.go` 的 `Update()`，在既有的標題、社群連結檢查之後、`repo.Save` 之前：

```go
for i, tier := range in.Sponsor.Tiers {
    if tier.Amt < PaymentAmountMin || tier.Amt > PaymentAmountMax {
        return nil, apperror.BadRequest(fmt.Sprintf("第 %d 個金額按鈕：金額需為 %d～%d 元的整數", i+1, PaymentAmountMin, PaymentAmountMax))
    }
}
```

- **錯誤格式**：沿用 `backend/README.md`「錯誤碼」表的 `BAD_REQUEST`（400），由 controller 以 `c.Error(err)` 交給 error-handling middleware 輸出 `{code, message}`；不新增錯誤碼。與既有「網站標題不可為空」「社群連結網址格式不正確」同一層、同一種寫法。
- **常數共用**：`PaymentAmountMin`／`PaymentAmountMax` 已在同一個 `service` 套件（`payment_service.go`），直接引用，不另定義，確保與建立付款的範圍一致。
- **為何放 service 不放 controller**：既有設定驗證都在 service，單元測試以 mock repository 驗證「被拒時沒有呼叫 `Save`」。
- **整數檢查**：`Amt` 是 Go `int`，非整數（如 `10.5`）在 `ShouldBindJSON` 就失敗，回既有的 400「設定內容格式錯誤」，service 不必再判斷。
- **訊息**：與前端 `validateSponsorTiers` 的訊息完全相同（「第 N 個金額按鈕：金額需為 10～20000 元的整數」），後台不論被前端或後端擋下，看到的文字都一樣。
- **controller**：只改 `Update` 的 swag 註解 `@Failure 400` 說明為「標題為空、社群連結網址格式不正確，或贊助檔位金額超出 10～20000」，再以 `swag init` 重新產生 `backend/docs/`。
- **相容性**：見 proposal.md「相容性注意」。不是破壞性變更：狀態碼、錯誤碼、路徑、成功回應都不變。

替代方案：在 controller 以 gin binding tag（`binding:"min=10,max=20000"`）檢查。不採用，因為 `SponsorTier` 在 `backend/internal/model/`（命中高風險樣式「資料表結構」），且 binding 錯誤訊息無法指出第幾個檔位。

### D1. `ApiError` 放在獨立的 `lib/api-error.mjs`

```js
export class ApiError extends Error {
  /** @param {string} message @param {number} status @param {string | null} code */
  constructor(message, status, code) { super(message); this.name = "ApiError"; this.status = status; this.code = code; }
}
export function isNotFoundError(err) { return err instanceof ApiError && err.status === 404; }
```

`api.js` 的 `request()` 在 `!res.ok` 時改丟 `new ApiError(message, res.status, envelope?.code ?? null)`，`message` 的產生方式不變。

- 為何不直接在 `api.js` 定義：`api.js` 讀 `window`、`sessionStorage`，`.mjs` 獨立檔才能被 `node --test` 直接 import（與 `auth-expiry.mjs` 同樣做法）。
- 為何不用 `Object.assign(new Error(), { status })`：`checkJs` 推不出 `status` 屬性，呼叫端還是要轉型。
- 網路錯誤（`fetch` 丟 `TypeError`）維持原樣，不包成 `ApiError`；對結果頁而言它和 5xx 一樣是「查詢失敗、繼續重查」。

### D2. 結果頁：兩個純函式決定「要不要重查」與「顯示什麼」

放在 `lib/sponsor.mjs`：

```js
/** 一次查詢結束後的處置 */
export function pollOutcome({ payment, notFound }) // → "stop" | "retry"
/** 結果頁要顯示的狀態 */
export function resultPageState({ tradeNo, payment, notFound, exhausted, queryFailed })
// → { view: "loading" | "pending" | "paid" | "failed" | "missing" | "unknown",
//     detail: null | "query-failed" | "not-reported",
//     showHome: boolean }
```

判斷順序（也是單元測試的案例表）：

| 條件（由上往下，先符合者勝） | view | detail | showHome |
|------|------|--------|----------|
| 沒有 `tradeNo` | `missing` | null | true |
| `notFound` | `missing` | null | true |
| `payment` 存在且 `resultView(status)` 為 `paid`／`failed`／`missing` | 同 `resultView` | null | true |
| `payment` 為 `pending` 且 `exhausted` | `unknown` | `queryFailed ? "query-failed" : "not-reported"` | true |
| `payment` 為 `pending` | `pending` | null | false |
| 沒有 `payment` 且 `exhausted` | `unknown` | `queryFailed ? "query-failed" : "not-reported"` | true |
| 其他 | `loading` | null | false |

`pollOutcome`：`notFound` → `stop`；`payment` 存在且 `resultView(status) !== "pending"` → `stop`；其餘 → `retry`（實際是否還有下一次由既有的 `nextPollDelay` 決定）。

元件改動：

- `catch (e)` 時 `isNotFoundError(e)` → `setNotFound(true)`，否則 `setQueryFailed(true)`；
- 以 `pollOutcome` 決定是否排下一次；
- 渲染只看 `resultPageState` 的回傳：`loading`／`pending` 顯示「付款處理中…」，`unknown` 顯示「還在確認付款結果」與依 `detail` 選的說明，`failed`／`missing` 顯示「付款未完成」，`showHome` 控制回首頁連結。刪掉原本第 74 行那段額外說明。

既有文案（「感謝你的蜂蜜檸檬！」「付款處理中…」「還在確認付款結果」「付款未完成」與兩種說明）不改字。

### D3. bfcache：`pageshow` 監聽

`sponsor-fab.jsx` 加一個 `useEffect`，註冊 `window` 的 `pageshow`，卸載時移除。處理函式以 `isBfcacheRestore(event)`（`lib/sponsor.mjs`，回傳 `!!(event && event.persisted)`）判斷，為真時：

- `setSubmitting(false)`、`setErr("")`；
- `setTsToken(null)` 並 `setTsReset(n => n + 1)`：token 已在建立付款時用掉，沿用既有「失敗後重設」的做法；
- 視窗開關狀態（`open`）維持原樣，讓訪客可以直接重送或關閉。

替代方案：在 `confirm()` 送出表單後立刻 `setSubmitting(false)`。不採用，因為導向綠界前的空檔裡按鈕會又變成可點，可能重複建立付款，違反規格「送出期間按鈕不可重複點擊」。

先前插入的隱藏表單留在 `document.body` 無害（下一次送出會再建立新的），不特別清理。

### D4. 後台「本月」：台北時區的當月前綴

`lib/sponsor.mjs` 新增：

```js
/** 台北時區的當月前綴，格式同後端 date 欄位的年月：「2026 / 12」 */
export function taipeiMonthPrefix(now) // now: Date
/** 後台 KPI；donations 為後端 /donations 回傳的陣列（新到舊） */
export function sponsorKpis(donations, now)
// → { total, count, monthTotal, monthCount, monthLabel /* "12 月" */, avg, latest /* 第一筆已付款或 null */ }
```

- `taipeiMonthPrefix` 用 `Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Taipei", year: "numeric", month: "2-digit" }).formatToParts(now)` 取年、月組字串，不依賴執行環境時區。`monthLabel` 為月份去掉前導 0 加「 月」。
- `sponsorKpis` 沿用既有規則：只計 `(x.status || "paid") === "paid"`；本月以 `(x.date || "").startsWith(prefix)` 比對；`avg` 為四捨五入整數。
- 以 `date`（建立時的台北日期）而非 `paid_at` 判定月份：`date` 就是列表顯示的日期，KPI 與列表一致；跨月最後一刻建立、隔月才付款的極少數情況會計入建立的月份，可接受。
- 元件取得 `now` 用 `const [now] = React.useState(() => new Date())`（lazy 初始值不算 render 期間的不純呼叫），避免 `react-hooks/purity`；後台頁面停留跨月的情況不處理（重新整理即更新）。

### D5. 後台檔位檢查

`lib/sponsor.mjs` 新增：

```js
/** @returns {{ ok: true } | { ok: false, index: number, message: string }} index 從 0 起算 */
export function validateSponsorTiers(tiers)
```

逐一以 `validateSponsorAmount(t.amt)` 檢查，第一個不通過就回傳，`message` 為「第 N 個金額按鈕：」加上 `validateSponsorAmount` 的訊息。`tiers` 不是陣列時視為 `ok: false, index: -1`。`admin-sponsor.jsx` 的 `save()` 在 `setSaving(true)` 之前呼叫，不通過就 `setErr(message)` 並返回。

- 金額輸入框維持 `type="number"`，加上 `min="10" max="20000" step="1"` 作為提示（與前台自訂金額欄一致），實際阻擋靠 `validateSponsorTiers`。
- 不檢查重複金額與說明文字：issue 只要求範圍，其餘不擴充。
- `message` 與後端 D0 的訊息逐字相同。前端先擋是為了即時回饋；後端擋是最終防線，所以 `save()` 的 `catch` 照舊把後端 400 的 `message` 顯示出來（既有行為，不用改）。

### D6. 設計同步 manifest

`admin-sponsor.jsx`（來源 `project/v2/admin-shell.jsx`）與 `sponsor-fab.jsx`（來源 `project/v2/front-home.jsx`）偏離設計稿，各在 `frontend/design-sync/manifest.json` 對應來源的 `deviations` 追加一筆 `issue: "SDP-242"`、`since: "2026-12-09"`（以實作日期為準）。`sponsor-result-page.jsx` 不在 manifest 中，不需要登記。不改任何 `sha256`。

## 資料流圖

```mermaid
flowchart TD
    %% 宣告區
    Open(["開啟 /sponsor/result"])
    HasTradeNo{"有 trade_no？"}
    Query("GET /payments/{trade_no}")
    Classify{"回應類型"}
    SetNotFound("notFound = true")
    SetPayment("payment = data")
    SetFailed("queryFailed = true")
    Outcome{"pollOutcome"}
    NextDelay{"nextPollDelay 還有？"}
    Wait("等待後重查")
    SetExhausted("exhausted = true")
    Render("resultPageState 決定畫面")
    ShowMissing(["付款未完成"])
    ShowPaid(["感謝畫面"])
    ShowPending(["付款處理中"])
    ShowUnknown(["還在確認付款結果"])

    %% 連線區
    Open ==> HasTradeNo
    HasTradeNo -- "否" --> Render
    HasTradeNo == "是" ==> Query
    Query ==> Classify
    Classify -- "404 ApiError" --> SetNotFound
    Classify == "200" ==> SetPayment
    Classify -- "其他錯誤" --> SetFailed
    SetNotFound --> Outcome
    SetPayment ==> Outcome
    SetFailed --> Outcome
    Outcome == "stop" ==> Render
    Outcome -- "retry" --> NextDelay
    NextDelay -- "有" --> Wait
    Wait --> Query
    NextDelay -- "用完" --> SetExhausted
    SetExhausted --> Render
    Render -- "missing / failed" --> ShowMissing
    Render == "paid" ==> ShowPaid
    Render -- "loading / pending" --> ShowPending
    Render -- "unknown" --> ShowUnknown
```

- 時序圖中 bfcache 還原時重設的是 `submitting`、`err`、Turnstile token（見 D3）。
- 輪詢間隔沿用 `nextPollDelay`：2、3、5、5、8、8、10、10 秒，共 8 次重查。
- 依據：`frontend/components/front/sponsor-result-page.jsx`、`frontend/lib/sponsor.mjs`、`frontend/lib/api.js`

```mermaid
flowchart LR
    %% 宣告區
    Donations[("db.donations")]
    Settings[("db.settings.sponsor")]
    Now("useState 取得 now")
    Kpis("sponsorKpis")
    Prefix("taipeiMonthPrefix")
    KpiCards(["四張 KPI 卡片"])
    TierForm("檔位表單")
    TierCheck{"validateSponsorTiers"}
    PutSettings("PUT /settings")
    ServiceCheck{"settingService.Update 檢查檔位"}
    SettingTable[("site_settings")]
    ShowErr(["第 N 個金額按鈕錯誤"])
    Saved(["已儲存"])

    %% 連線區
    Donations --> Kpis
    Now --> Prefix
    Prefix --> Kpis
    Kpis --> KpiCards
    Settings --> TierForm
    TierForm ==> TierCheck
    TierCheck == "ok" ==> PutSettings
    TierCheck -- "不通過" --> ShowErr
    PutSettings ==> ServiceCheck
    ServiceCheck == "ok" ==> SettingTable
    SettingTable ==> Saved
    ServiceCheck -- "400 BAD_REQUEST" --> ShowErr
```

- 後端檢查在標題、社群連結檢查之後；任一檢查失敗都不寫入 `site_settings`。
- 依據：`frontend/components/admin/admin-sponsor.jsx`、`frontend/lib/sponsor.mjs`、`backend/internal/service/setting_service.go`

## 前後端互動時序圖

結果頁查無交易（問題 1）與從綠界返回（問題 3）：

```mermaid
sequenceDiagram
    actor Visitor as 訪客
    participant Fab as 贊助視窗
    participant Result as 結果頁
    participant Api as 後端 API
    participant Ecpay as 綠界

    Visitor->>Fab: 按「贊助」
    Fab->>Api: POST /payments
    Api-->>Fab: 200 action_url、params
    Note over Fab: submitting = true
    Fab->>Ecpay: 表單 POST 導向
    Visitor->>Fab: 按瀏覽器上一頁
    Note over Fab: pageshow persisted 時重設狀態
    Visitor->>Fab: 可再送出或關閉視窗

    Visitor->>Result: 開啟 ?trade_no=不存在
    Result->>Api: GET /payments/{trade_no}
    Api-->>Result: 404 NOT_FOUND
    Note over Result: ApiError 404，停止重查
    Result-->>Visitor: 付款未完成、回首頁
```

| participant | 對應 |
|------|------|
| 贊助視窗 | `frontend/components/front/sponsor-fab.jsx` |
| 結果頁 | `frontend/components/front/sponsor-result-page.jsx` |
| 後端 API | `POST /api/v1/payments`、`GET /api/v1/payments/{trade_no}`（皆既有、本次不改） |

後台儲存檔位（問題 5）：前端先擋，繞過畫面直接呼叫 API 時由後端擋。

```mermaid
sequenceDiagram
    actor Admin as 管理員
    participant Panel as 贊助管理
    participant Api as 後端 API
    participant Svc as 設定 service
    participant Db as 資料庫

    Admin->>Panel: 改檔位金額、按儲存
    alt 前端檢查不通過
        Panel-->>Admin: 第 N 個金額按鈕錯誤
    else 前端檢查通過
        Panel->>Api: PUT /settings
        Api->>Svc: Update
        alt 檔位超出範圍
            Svc-->>Api: BadRequest
            Api-->>Panel: 400 BAD_REQUEST
            Panel-->>Admin: 顯示後端訊息
        else 全部合法
            Svc->>Db: Save
            Api-->>Panel: 200 設定
            Panel-->>Admin: 已儲存
        end
    end
```

| participant | 對應 |
|------|------|
| 贊助管理 | `frontend/components/admin/admin-sponsor.jsx` |
| 後端 API | `PUT /api/v1/settings`（`backend/internal/controller/setting_controller.go`，需管理員 JWT） |
| 設定 service | `backend/internal/service/setting_service.go` |

KPI 只用既有的 `GET /api/v1/donations` 資料在前端計算，沒有新增往返。

## 執行驗證觀察點

結果頁是 client component，404 的處理只在瀏覽器執行後才看得到；`CLAUDE.md` 的前台啟動沒有設定 `API_BASE_URL`（瀏覽器會打預設的 `localhost:8080`），所以觀察點 2 以 Playwright 攔截 `/api/v1/payments/**` 回 404，不依賴前台連到哪個後端。Playwright 與 Chromium 已由 SDP-214 安裝（`@playwright/test` 為 devDependency，瀏覽器在使用者快取；若缺少，先在 `frontend/` 跑 `npx playwright install chromium`）。指令在 worktree 根目錄執行。

1. `curl -s -o /dev/null -w '%{http_code}' localhost:18080/api/v1/payments/LDNOTEXIST0000` → `404`（前端依賴的後端行為）
2. `(cd frontend && node --input-type=module -e "import{chromium}from'@playwright/test';const b=await chromium.launch();const p=await b.newPage();let n=0;await p.route('**/api/v1/payments/**',r=>{n++;return r.fulfill({status:404,contentType:'application/json',body:JSON.stringify({code:'NOT_FOUND',message:'not found',data:null})})});await p.goto('http://localhost:3100/sponsor/result?trade_no=LDNOTEXIST0000');await p.getByText('付款未完成').waitFor({timeout:5000});await p.waitForTimeout(4000);const u=await p.getByText('還在確認付款結果').count();console.log('missing-ok queries='+n+' unknown='+u);await b.close()")` → `missing-ok queries=1 unknown=0`（5 秒內出現「付款未完成」，之後 4 秒內沒有再查詢，也沒有出現「還在確認付款結果」）
3. `(cd frontend && node --input-type=module -e "import{chromium}from'@playwright/test';const b=await chromium.launch();const p=await b.newPage();await p.route('**/api/v1/payments/**',r=>r.fulfill({status:200,contentType:'application/json',body:JSON.stringify({code:'OK',message:'ok',data:{trade_no:'LDPAID',amount:60,status:'paid'}})}));await p.goto('http://localhost:3100/sponsor/result?trade_no=LDPAID');await p.getByText('感謝你的蜂蜜檸檬！').waitFor({timeout:5000});console.log('paid-ok');await b.close()")` → `paid-ok`（改寫結果頁後，已付款畫面仍正常）

後端檔位檢查（問題 5）。管理員帳密用 `CLAUDE.md` 啟動指令的 `admin`／`ld-check-admin`（`turnstile` 開關預設停用，登入不需 token）；JSON 以 `python3` 處理，不依賴 `jq`。觀察點 4～6 依序執行（共用 `TOKEN`，在同一個 shell 內跑）：

4. 超出範圍被拒：`TOKEN=$(curl -s -X POST localhost:18080/api/v1/auth/login -H 'Content-Type: application/json' -d '{"username":"admin","password":"ld-check-admin"}' | python3 -c 'import json,sys;print(json.load(sys.stdin)["data"]["token"])'); curl -s localhost:18080/api/v1/settings | python3 -c 'import json,sys;d=json.load(sys.stdin)["data"];d["sponsor"]["tiers"][1]["amt"]=5;print(json.dumps(d))' | curl -s -w ' %{http_code}' -X PUT localhost:18080/api/v1/settings -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' --data @-` → 回應含 `"code":"BAD_REQUEST"` 與「第 2 個金額按鈕」，結尾為 ` 400`
5. 被拒後設定未變：`curl -s localhost:18080/api/v1/settings | python3 -c 'import json,sys;print(json.load(sys.stdin)["data"]["sponsor"]["tiers"][1]["amt"])'` → `60`（空資料庫的 seed 值，不是 `5`）
6. 上限邊界可存：`curl -s localhost:18080/api/v1/settings | python3 -c 'import json,sys;d=json.load(sys.stdin)["data"];d["sponsor"]["tiers"][1]["amt"]=20000;print(json.dumps(d))' | curl -s -o /dev/null -w '%{http_code}' -X PUT localhost:18080/api/v1/settings -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' --data @-` → `200`（資料庫在停止時以 `down -v` 清除，不必還原）

問題 2（輪詢用完約 51 秒）、問題 3（bfcache）、問題 4 與問題 5 的後台畫面（需要管理員登入的 client 頁面）不設執行觀察點，由 `npm run test:design` 中 `resultPageState`、`isBfcacheRestore`、`taipeiMonthPrefix`／`sponsorKpis`、`validateSponsorTiers` 的單元測試涵蓋。

## 變異測試目標

本專案尚未設定變異測試指令（integrator 會記為略過）；若之後啟用，本次要驗的模組：

- `frontend/lib/sponsor.mjs`：`pollOutcome`、`resultPageState`（結果頁的判斷順序，錯一條就會顯示錯誤的付款結果）、`taipeiMonthPrefix`、`sponsorKpis`（只計已付款與月份邊界）、`validateSponsorTiers`（金額邊界 10／20000）。
- `frontend/lib/api-error.mjs`：`isNotFoundError`。
- `backend/internal/service/setting_service.go`：`Update()` 的檔位金額檢查（邊界 10／20000、被拒時不呼叫 `Save`）。

## Risks / Trade-offs

- [`request()` 改丟子類別，若有呼叫端用 `e.constructor === Error` 判斷會失效] → 已搜尋 `frontend/`，呼叫端只讀 `e.message`；`ApiError` 繼承 `Error`，`instanceof Error` 仍為真。
- [`Intl` 時區資料不足的執行環境] → Node 24 與現代瀏覽器內建完整 ICU；單元測試以固定 UTC 時間驗證跨月邊界。
- [Safari 對 bfcache 與 `pageshow` 的行為差異] → `pageshow` 在各主流瀏覽器都會觸發，`persisted` 為真才重設；沒有進 bfcache 的情況頁面本來就會重新載入，狀態自然是初始值。
- [正式環境若已存有超出範圍的檔位，部署後任何設定更新都會被 400 擋下，包含「網站設定」分頁只改標題] → 錯誤訊息指出第幾個檔位，管理員到「贊助管理」改正即可；seed 值都在範圍內。部署後若遇到，屬資料修正，不需回滾。
- [前後端各有一份範圍常數] → 前端 `SPONSOR_AMOUNT_MIN/MAX` 已有測試鎖定與後端一致（`sponsor.test.mjs`「金額常數與後端一致」）；後端共用 `PaymentAmountMin/Max`，不再多一份。

## Migration Plan

沒有資料表或環境變數變動。前後端可依 Woodpecker CD 的一般順序部署：後端先上線時，舊前端送出無效檔位會收到後端 400 並顯示訊息；前端先上線時，前端檢查已生效。回滾即 revert。

## 待確認

無。後端檔位檢查是否一併做，user 已於 2026-12-09 決定本次一併做。
