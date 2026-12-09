import { test } from "node:test";
import assert from "node:assert/strict";
import { ApiError, isNotFoundError } from "./api-error.mjs";

test("isNotFoundError：404 的 ApiError 為真", () => {
  assert.equal(isNotFoundError(new ApiError("not found", 404, "NOT_FOUND")), true);
});

test("isNotFoundError：其他狀態、一般錯誤與空值為假", () => {
  assert.equal(isNotFoundError(new ApiError("bad", 400, "BAD_REQUEST")), false);
  assert.equal(isNotFoundError(new ApiError("boom", 500, null)), false);
  assert.equal(isNotFoundError(new Error("not found")), false);
  assert.equal(isNotFoundError(new TypeError("Failed to fetch")), false);
  assert.equal(isNotFoundError(null), false);
});

test("ApiError：是 Error、保留 message、status、code", () => {
  const e = new ApiError("找不到", 404, "NOT_FOUND");
  assert.equal(e instanceof Error, true);
  assert.equal(e.message, "找不到");
  assert.equal(e.status, 404);
  assert.equal(e.code, "NOT_FOUND");
  assert.equal(e.name, "ApiError");
});
