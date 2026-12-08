// frontend/lib/auth-expiry.mjs
// 判斷一次 API 回應是否代表「已登入的工作階段逾期」：401 且該請求送出時帶有權杖。
// 未帶權杖的 401（例如登入失敗）不算逾期，不顯示「登入已逾期」提示。

/**
 * @param {number} status HTTP 狀態碼
 * @param {boolean} hadToken 請求送出時是否帶了 Authorization 權杖
 * @returns {boolean}
 */
export function isSessionExpired(status, hadToken) {
  return status === 401 && hadToken === true;
}
