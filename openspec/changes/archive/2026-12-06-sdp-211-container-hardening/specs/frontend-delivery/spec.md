## ADDED Requirements

### Requirement: 前端容器以最小權限執行並輪替 log
前端 Staging 與 Production 的 compose（`deploy/web/`）的 web 服務 SHALL 設定唯讀根檔案系統，只有 `/tmp` 與 Next.js 快取目錄 `/app/.next/cache` 以 tmpfs 提供寫入；MUST 移除全部 Linux capability 且不加回任何一項；MUST 禁止行程取得新權限（`no-new-privileges`）；MUST 使用 `json-file` log driver，單檔上限 `10m`、最多 `3` 個檔案。加固後 web 服務 MUST 仍能通過健康檢查，首頁、`/blog` 與 `/runtime-config.js` 回 200。

#### Scenario: 加固設定生效
- **WHEN** 以 `docker inspect` 查看 web 容器
- **THEN** `ReadonlyRootfs` 為 `true`，`CapDrop` 為 `[ALL]`，`SecurityOpt` 含 `no-new-privileges:true`，`LogConfig` 為 `json-file` 且含 `max-size: 10m`、`max-file: 3`

#### Scenario: 不以 root 執行
- **WHEN** 在 web 容器內執行 `id -u`
- **THEN** 輸出不是 `0`

#### Scenario: 根檔案系統唯讀
- **WHEN** 在 web 容器內對 tmpfs 以外的路徑（例：`/app/probe`）寫入
- **THEN** 寫入失敗

#### Scenario: 加固後仍正常服務
- **WHEN** 以加固後的設定啟動 web 容器
- **THEN** 容器變成 healthy，`/`、`/blog`、`/runtime-config.js` 回 200，且容器 log 沒有唯讀檔案系統錯誤（`EROFS`）
