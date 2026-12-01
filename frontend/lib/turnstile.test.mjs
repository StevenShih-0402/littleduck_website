// frontend/lib/turnstile.test.mjs
import { test } from "node:test";
import assert from "node:assert/strict";
import { TURNSTILE_HEADER, turnstileHeaders, normalizeSiteKey } from "./turnstile.mjs";

test("標頭名稱", () => {
  assert.equal(TURNSTILE_HEADER, "X-Turnstile-Token");
});

test("turnstileHeaders：有 token 帶標頭", () => {
  assert.deepEqual(turnstileHeaders("abc"), { "X-Turnstile-Token": "abc" });
});

test("turnstileHeaders：空或非字串回空物件", () => {
  for (const v of ["", null, undefined, 5, {}]) assert.deepEqual(turnstileHeaders(v), {}, String(v));
});

test("normalizeSiteKey：去空白、空值回 null", () => {
  assert.equal(normalizeSiteKey(" 0x4 "), "0x4");
  assert.equal(normalizeSiteKey(""), null);
  assert.equal(normalizeSiteKey(undefined), null);
});

test("turnstileBlocksSubmit：只有 show 擋送出，preview／hide 不擋", async () => {
  const { turnstileBlocksSubmit } = await import("./turnstile.mjs");
  assert.equal(turnstileBlocksSubmit("show"), true);
  assert.equal(turnstileBlocksSubmit("preview"), false);
  assert.equal(turnstileBlocksSubmit("hide"), false);
});
