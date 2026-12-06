<!--
  review.md：由 /ship-issue 主對話寫入（代 reviewer、內建 /code-review 與 /security-review）。只追加：每輪審查加一節「第 N 輪」，不改寫前面的輪次。
  「已審到」是下一輪增量審查的起點：PR 前寫審查當下的 HEAD SHA；PR 中寫該輪的收尾 HEAD（handoff.md 收尾紀錄的值）。
-->
# 程式碼審查：sdp-213-ci-supply-chain

## 第 1 輪 — PR 前 — 2026-12-07

- **範圍**：origin/main...HEAD（第 1 輪）
- **已審到**：7b84939616404ae31788ca3e1dcf9877c0e646ee
- **審查指令**：
  - PR 前：reviewer 審查模式（已派）
- **高風險檔案**：`.woodpecker/**`、`deploy/**`、`backend/Dockerfile`、`frontend/Dockerfile`、`backend/docker-compose*.yml`（PR 中 /code-review 用 high，並跑 /security-review）

| # | 端 | 來源 | 嚴重度 | 信心度 | 檔案:行號 | 對應需求 | 說明 | 處理 |
|---|----|------|--------|--------|-----------|---------|------|------|
| 1 | BE | reviewer | 低 | 高 | deploy/ci/check-image-digests.sh:51 | tasks 2.1；supply-chain-security › 第三方映像以 digest 釘選 › 自家映像以變數帶入 | 值以 `${` 開頭一律放行，`image: ${PG_IMAGE:-postgres:16}` 這類「變數＋未釘選預設值」會通過檢查；現有檔案都是 `${…:?…}`，目前無實際漏洞。建議只放行 `${VAR}`／`${VAR:?…}`，有 `:-`／`-` 預設值時檢查預設值，並補測試案例 | PR 備註 |
| 2 | BE | reviewer | 低 | 高 | deploy/ci/check-image-digests.sh:56 | tasks 2.1；supply-chain-security › 第三方映像以 digest 釘選 › 新增未釘選的映像 | 只認行首 `FROM ` 加單一空白；縮排的 `FROM` 或 `FROM` 後接 tab 會被跳過，未釘選基底映像靜默通過；現有 Dockerfile 無此寫法。建議去行首空白後以 `^FROM[ \t]+` 比對，並補測試案例 | PR 備註 |

- **結果**：通過
