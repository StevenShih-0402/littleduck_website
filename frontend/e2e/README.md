# e2e 測試（Playwright）

打真正的後端與 Cloudflare 官方測試金鑰，驗證管理員登入、留言、贊助付款三條路徑（規格：`e2e-testing`）。只在本機執行，尚未接進 CI。

## 前置（每台機器一次）

```bash
cd frontend
npm ci
npx playwright install chromium   # 需要連外網路，下載到使用者快取
```

## 指令順序

```bash
npm run build          # 前台建置（e2e 不會自動 build）
npm run e2e:env:up     # 起 backend/docker-compose.e2e.yml：db、api :18090、api-ts-fail :18091
npm run e2e            # Playwright 自動以 next start -p 3200 啟動前台並跑全部測試
npm run e2e -- e2e/comments.spec.mjs   # 只跑一個檔案
npm run e2e:env:down   # 拆環境並清空資料（tmpfs）
```

環境可以不拆、連續重跑；e2e 的埠（3200、18090、18091）與執行驗證（3100、18080）不同，可同時存在。看失敗報告：`npx playwright show-report`。

## 設計重點

- **隔離**：每個測試一個隨機的模擬用戶端 IP（IPv6 文件網段 `2001:db8::/32`），以 `X-Forwarded-For` 帶到後端，限流與登入封鎖只影響該測試。IPv4 的 TEST-NET 位址只有幾百個，連續重跑會撞到上一輪已被封鎖的 IP，所以改用 IPv6。依賴後端預設的 `TRUSTED_PROXIES`（信任 Docker 閘道）；改了這個值，隔離會失效。
- **功能開關**：`admin` fixture 開場與收場都把全部開關還原為登記表預設值（`fixtures.mjs` 的 `FEATURE_DEFAULTS`，要和後端 `featureRegistry` 保持一致）。測試必須單一 worker 依序執行。
- **固定失敗的 Turnstile**：`scenario.failSiteKey = true` 把 `/runtime-config.js` 的 site key 換成固定失敗的 key；`scenario.failBackendPaths = ['/api/v1/comments']` 把該路徑的 POST 轉給 18091（固定失敗 secret）。
- **綠界**：對 `payment-stage.ecpay.com.tw` 的請求被攔截（不放行），表單欄位收集在 `scenario.ecpay`。
- 登入會讓 IP 累計失敗次數：5 次密碼錯誤封鎖 15 分鐘，每分鐘最多 10 次登入請求；寫測試時用 `clientIp` 之外的新 IP（`newClientIp()`）開新 context。

## 常見失敗

- **離線或連不到 Cloudflare**：Turnstile 相關測試會失敗，畫面顯示「機器人驗證載入失敗」，或 API 回 503 `TURNSTILE_UNAVAILABLE`。其他測試不受影響。
- **連不到 localhost:18090**：忘了 `npm run e2e:env:up`。
- **前台 404 或舊畫面**：忘了 `npm run build`，或 3200 埠被舊的 `next start` 佔住（`reuseExistingServer`）。
- **`next start` 印出 standalone 警告**：可忽略，e2e 只用它啟動建置產物。
