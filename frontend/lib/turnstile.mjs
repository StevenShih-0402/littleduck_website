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

/**
 * 缺 token 時是否要停用送出鈕：只有開關真的啟用（"show"）才擋；
 * 管理員預覽（"preview"）與隱藏（"hide"）都不擋，與後端「停用時管理員不帶 token 放行」一致。
 * @param {"show" | "preview" | "hide"} mode gateMode 的結果
 * @returns {boolean}
 */
export function turnstileBlocksSubmit(mode) {
  return mode === "show";
}
