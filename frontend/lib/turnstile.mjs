// frontend/lib/turnstile.mjs
// Turnstile 純函式：標頭名稱、token 轉標頭、site key 正規化。

export { normalizeSiteKey } from "./runtime-config.mjs";

/** 後端驗證 token 的請求標頭名稱 */
export const TURNSTILE_HEADER = "X-Turnstile-Token";

/**
 * token 轉成額外請求標頭；沒有 token（空、非字串）回空物件。
 * @param {unknown} token
 * @returns {Record<string, string>}
 */
export function turnstileHeaders(token) {
  if (typeof token !== "string" || !token) return {};
  return { [TURNSTILE_HEADER]: token };
}
