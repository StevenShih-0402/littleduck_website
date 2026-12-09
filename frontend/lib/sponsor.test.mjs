import { test } from "node:test";
import assert from "node:assert/strict";
import {
  SPONSOR_AMOUNT_MIN, SPONSOR_AMOUNT_MAX, validateSponsorAmount, resultView, nextPollDelay,
  pollOutcome, resultPageState, isBfcacheRestore,
  taipeiMonthPrefix, sponsorKpis, validateSponsorTiers,
} from "./sponsor.mjs";

test("金額常數與後端一致", () => {
  assert.equal(SPONSOR_AMOUNT_MIN, 10);
  assert.equal(SPONSOR_AMOUNT_MAX, 20000);
});

test("validateSponsorAmount：邊界值", () => {
  assert.equal(validateSponsorAmount(10).ok, true);
  assert.equal(validateSponsorAmount(20000).ok, true);
  assert.equal(validateSponsorAmount(9).ok, false);
  assert.equal(validateSponsorAmount(20001).ok, false);
  assert.equal(validateSponsorAmount(0).ok, false);
  assert.equal(validateSponsorAmount(-50).ok, false);
});

test("validateSponsorAmount：非整數與非數字", () => {
  for (const v of [10.5, NaN, Infinity, "100", null, undefined]) {
    const r = validateSponsorAmount(v);
    assert.equal(r.ok, false);
  }
  const r = validateSponsorAmount(5);
  assert.equal(r.ok, false);
  assert.match(r.message, /10/);
  assert.match(r.message, /20000/);
});

test("resultView：三種狀態與其他", () => {
  assert.equal(resultView("paid"), "paid");
  assert.equal(resultView("pending"), "pending");
  assert.equal(resultView("failed"), "failed");
  for (const v of ["", "PAID", null, undefined, 1, "unknown"]) {
    assert.equal(resultView(v), "missing");
  }
});

test("nextPollDelay：遞增且有限次數後回 null", () => {
  let n = 0;
  let prev = 0;
  while (nextPollDelay(n) !== null) {
    const d = nextPollDelay(n);
    assert.ok(d >= prev && d > 0);
    prev = d;
    n++;
    assert.ok(n < 100);
  }
  assert.ok(n >= 5);
  assert.equal(nextPollDelay(n), null);
  assert.equal(nextPollDelay(-1), null);
  assert.equal(nextPollDelay(1.5), null);
});

test("pollOutcome：404 與終態停止，pending 與查詢失敗重查", () => {
  assert.equal(pollOutcome({ payment: null, notFound: true }), "stop");
  assert.equal(pollOutcome({ payment: { status: "pending" }, notFound: true }), "stop");
  assert.equal(pollOutcome({ payment: { status: "paid" }, notFound: false }), "stop");
  assert.equal(pollOutcome({ payment: { status: "failed" }, notFound: false }), "stop");
  assert.equal(pollOutcome({ payment: { status: "weird" }, notFound: false }), "stop");
  assert.equal(pollOutcome({ payment: { status: "pending" }, notFound: false }), "retry");
  assert.equal(pollOutcome({ payment: null, notFound: false }), "retry");
});

const base = { tradeNo: "LD1", payment: null, notFound: false, exhausted: false, queryFailed: false };

test("resultPageState：沒有 tradeNo 為 missing", () => {
  assert.deepEqual(resultPageState({ ...base, tradeNo: "" }), { view: "missing", detail: null, showHome: true });
});

test("resultPageState：notFound 優先於 payment 與 exhausted", () => {
  const r = resultPageState({ ...base, notFound: true, payment: { status: "paid" }, exhausted: true });
  assert.deepEqual(r, { view: "missing", detail: null, showHome: true });
});

test("resultPageState：paid／failed／未知狀態", () => {
  assert.deepEqual(resultPageState({ ...base, payment: { status: "paid" } }), { view: "paid", detail: null, showHome: true });
  assert.deepEqual(resultPageState({ ...base, payment: { status: "failed" } }), { view: "failed", detail: null, showHome: true });
  assert.deepEqual(resultPageState({ ...base, payment: { status: "zzz" } }), { view: "missing", detail: null, showHome: true });
});

test("resultPageState：pending 輪詢中為 pending，用完為 unknown", () => {
  const p = { status: "pending" };
  assert.deepEqual(resultPageState({ ...base, payment: p }), { view: "pending", detail: null, showHome: false });
  assert.deepEqual(resultPageState({ ...base, payment: p, exhausted: true }), { view: "unknown", detail: "not-reported", showHome: true });
  assert.deepEqual(resultPageState({ ...base, payment: p, exhausted: true, queryFailed: true }), { view: "unknown", detail: "query-failed", showHome: true });
});

test("resultPageState：沒有 payment 時 exhausted 的 detail 依 queryFailed", () => {
  assert.deepEqual(resultPageState({ ...base, exhausted: true }), { view: "unknown", detail: "not-reported", showHome: true });
  assert.deepEqual(resultPageState({ ...base, exhausted: true, queryFailed: true }), { view: "unknown", detail: "query-failed", showHome: true });
});

test("resultPageState：查詢中為 loading（queryFailed 也不影響）", () => {
  assert.deepEqual(resultPageState(base), { view: "loading", detail: null, showHome: false });
  assert.deepEqual(resultPageState({ ...base, queryFailed: true }), { view: "loading", detail: null, showHome: false });
});

test("isBfcacheRestore", () => {
  assert.equal(isBfcacheRestore({ persisted: true }), true);
  assert.equal(isBfcacheRestore({ persisted: false }), false);
  assert.equal(isBfcacheRestore(undefined), false);
  assert.equal(isBfcacheRestore(null), false);
});

test("taipeiMonthPrefix：以台北時區判定月份邊界", () => {
  assert.equal(taipeiMonthPrefix(new Date("2026-11-30T17:00:00Z")), "2026 / 12");
  assert.equal(taipeiMonthPrefix(new Date("2026-12-31T15:59:59Z")), "2026 / 12");
  assert.equal(taipeiMonthPrefix(new Date("2026-12-31T16:00:00Z")), "2027 / 01");
});

test("sponsorKpis：只計已付款、本月只計當月", () => {
  const now = new Date("2026-12-09T00:00:00Z");
  const k = sponsorKpis([
    { amt: 100, date: "2026 / 12 / 08", status: "paid" },
    { amt: 50, date: "2026 / 12 / 01" }, // 舊資料沒有 status
    { amt: 999, date: "2026 / 12 / 05", status: "pending" },
    { amt: 999, date: "2026 / 12 / 05", status: "failed" },
    { amt: 200, date: "2025 / 12 / 20", status: "paid" }, // 不同年同月
    { amt: 30, date: "2026 / 11 / 30", status: "paid" },
  ], now);
  assert.equal(k.total, 380);
  assert.equal(k.count, 4);
  assert.equal(k.monthTotal, 150);
  assert.equal(k.monthCount, 2);
  assert.equal(k.monthLabel, "12 月");
  assert.equal(k.avg, 95);
  assert.deepEqual(k.latest, { amt: 100, date: "2026 / 12 / 08", status: "paid" });
});

test("sponsorKpis：月份標籤去掉前導 0；空陣列各值為 0", () => {
  const now = new Date("2026-01-15T00:00:00Z");
  const k = sponsorKpis([], now);
  assert.deepEqual(k, { total: 0, count: 0, monthTotal: 0, monthCount: 0, monthLabel: "1 月", avg: 0, latest: null });
});

test("validateSponsorTiers：邊界通過", () => {
  assert.deepEqual(validateSponsorTiers([{ amt: 10 }, { amt: 20000 }]), { ok: true });
  assert.deepEqual(validateSponsorTiers([]), { ok: true });
});

test("validateSponsorTiers：不合法金額回傳正確 index 與訊息", () => {
  for (const bad of [9, 20001, 0, 10.5, NaN]) {
    const r = validateSponsorTiers([{ amt: 60 }, { amt: 100 }, { amt: bad }]);
    assert.equal(r.ok, false);
    assert.equal(r.index, 2);
    assert.equal(r.message, "第 3 個金額按鈕：金額需為 10～20000 元的整數");
  }
  assert.deepEqual(validateSponsorTiers([{ amt: 5 }, { amt: 1 }]), { ok: false, index: 0, message: "第 1 個金額按鈕：金額需為 10～20000 元的整數" });
});

test("validateSponsorTiers：非陣列回 index -1", () => {
  const r = validateSponsorTiers(undefined);
  assert.equal(r.ok, false);
  assert.equal(r.index, -1);
});
