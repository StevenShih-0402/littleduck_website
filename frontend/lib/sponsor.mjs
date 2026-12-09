// frontend/lib/sponsor.mjs
// 贊助純函式：金額上下限驗證、結果頁顯示狀態、輪詢間隔。

/** 與後端 PaymentService 的金額上下限同值（新台幣元） */
export const SPONSOR_AMOUNT_MIN = 10;
export const SPONSOR_AMOUNT_MAX = 20000;

/**
 * 驗證贊助金額：須為 SPONSOR_AMOUNT_MIN～SPONSOR_AMOUNT_MAX（含）的整數。
 * @param {unknown} amount
 * @returns {{ ok: boolean, message?: string }}
 */
export function validateSponsorAmount(amount) {
  const range = "金額需為 " + SPONSOR_AMOUNT_MIN + "～" + SPONSOR_AMOUNT_MAX + " 元的整數";
  if (typeof amount !== "number" || !Number.isInteger(amount)) return { ok: false, message: range };
  if (amount < SPONSOR_AMOUNT_MIN || amount > SPONSOR_AMOUNT_MAX) return { ok: false, message: range };
  return { ok: true };
}

/**
 * 付款狀態對應的結果頁顯示。
 * @param {unknown} status
 * @returns {"paid" | "pending" | "failed" | "missing"}
 */
export function resultView(status) {
  if (status === "paid" || status === "pending" || status === "failed") return status;
  return "missing";
}

/** 輪詢延遲（毫秒），依序遞增；次數用盡回 null */
const POLL_DELAYS = [2000, 3000, 5000, 5000, 8000, 8000, 10000, 10000];

/**
 * @param {number} attempt 從 0 起算的已輪詢次數
 * @returns {number | null}
 */
export function nextPollDelay(attempt) {
  if (!Number.isInteger(attempt) || attempt < 0 || attempt >= POLL_DELAYS.length) return null;
  return POLL_DELAYS[attempt];
}

/**
 * 一次查詢結束後的處置：查無（404）或已有終態即停止，其餘（pending、查詢失敗）才重查。
 * 實際是否還有下一次由 nextPollDelay 決定。
 * @param {{ payment: { status?: unknown } | null | undefined, notFound: boolean }} state
 * @returns {"stop" | "retry"}
 */
export function pollOutcome({ payment, notFound }) {
  if (notFound) return "stop";
  if (payment && resultView(payment.status) !== "pending") return "stop";
  return "retry";
}

/**
 * 結果頁要顯示的狀態（由上往下，先符合者勝）。
 * @param {{
 *   tradeNo: string,
 *   payment: { status?: unknown } | null | undefined,
 *   notFound: boolean,
 *   exhausted: boolean,
 *   queryFailed: boolean,
 * }} state
 * @returns {{
 *   view: "loading" | "pending" | "paid" | "failed" | "missing" | "unknown",
 *   detail: null | "query-failed" | "not-reported",
 *   showHome: boolean,
 * }}
 */
export function resultPageState({ tradeNo, payment, notFound, exhausted, queryFailed }) {
  if (!tradeNo) return { view: "missing", detail: null, showHome: true };
  if (notFound) return { view: "missing", detail: null, showHome: true };
  const unknown = {
    view: /** @type {"unknown"} */ ("unknown"),
    detail: /** @type {"query-failed" | "not-reported"} */ (queryFailed ? "query-failed" : "not-reported"),
    showHome: true,
  };
  if (payment) {
    const view = resultView(payment.status);
    if (view !== "pending") return { view, detail: null, showHome: true };
    if (exhausted) return unknown;
    return { view: "pending", detail: null, showHome: false };
  }
  if (exhausted) return unknown;
  return { view: "loading", detail: null, showHome: false };
}

/**
 * pageshow 事件是否為 bfcache 還原（上一頁返回時頁面狀態原樣保留）。
 * @param {{ persisted?: boolean } | null | undefined} event
 * @returns {boolean}
 */
export function isBfcacheRestore(event) {
  return !!(event && event.persisted);
}

/**
 * 台北時區的當月前綴，格式同後端 date 欄位的年月：「2026 / 12」。
 * @param {Date} now
 * @returns {string}
 */
export function taipeiMonthPrefix(now) {
  const parts = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Taipei", year: "numeric", month: "2-digit" }).formatToParts(now);
  const year = parts.find((p) => p.type === "year")?.value ?? "";
  const month = parts.find((p) => p.type === "month")?.value ?? "";
  return year + " / " + month;
}

/**
 * 後台 KPI；donations 為後端 /donations 回傳的陣列（新到舊），只計已付款（沒有 status 的舊資料視為已付款）。
 * @param {Array<{ amt?: number, date?: string, status?: string }>} donations
 * @param {Date} now
 */
export function sponsorKpis(donations, now) {
  const paid = (donations || []).filter((x) => (x.status || "paid") === "paid");
  const prefix = taipeiMonthPrefix(now);
  const month = paid.filter((x) => (x.date || "").startsWith(prefix));
  const total = paid.reduce((s, x) => s + (x.amt || 0), 0);
  const monthTotal = month.reduce((s, x) => s + (x.amt || 0), 0);
  const monthNumber = Number(prefix.slice(-2));
  return {
    total,
    count: paid.length,
    monthTotal,
    monthCount: month.length,
    monthLabel: monthNumber + " 月",
    avg: paid.length ? Math.round(total / paid.length) : 0,
    latest: paid.length ? paid[0] : null,
  };
}

/**
 * 檢查後台贊助檔位金額；index 從 0 起算，訊息與後端一致。
 * @param {unknown} tiers
 * @returns {{ ok: true } | { ok: false, index: number, message: string }}
 */
export function validateSponsorTiers(tiers) {
  if (!Array.isArray(tiers)) return { ok: false, index: -1, message: "贊助檔位格式不正確" };
  for (let i = 0; i < tiers.length; i++) {
    const r = validateSponsorAmount(tiers[i] && tiers[i].amt);
    if (!r.ok) return { ok: false, index: i, message: "第 " + (i + 1) + " 個金額按鈕：" + r.message };
  }
  return { ok: true };
}
