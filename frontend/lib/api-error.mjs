// frontend/lib/api-error.mjs
// API 錯誤：帶 HTTP 狀態碼與後端錯誤碼，讓呼叫端能區分 404 與其他失敗（SDP-242）。

export class ApiError extends Error {
  /**
   * @param {string} message
   * @param {number} status HTTP 狀態碼
   * @param {string | null} code 後端 envelope 的錯誤碼
   */
  constructor(message, status, code) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

/**
 * 是否為 404 的 API 錯誤。
 * @param {unknown} err
 * @returns {boolean}
 */
export function isNotFoundError(err) {
  return err instanceof ApiError && err.status === 404;
}
