import { test } from "node:test";
import assert from "node:assert/strict";
import { isSessionExpired } from "./auth-expiry.mjs";

test("401 且帶權杖：逾期", () => {
  assert.equal(isSessionExpired(401, true), true);
});

test("401 但沒帶權杖：不算逾期", () => {
  assert.equal(isSessionExpired(401, false), false);
});

test("403 帶權杖：不算逾期", () => {
  assert.equal(isSessionExpired(403, true), false);
});

test("200 帶權杖：不算逾期", () => {
  assert.equal(isSessionExpired(200, true), false);
});
