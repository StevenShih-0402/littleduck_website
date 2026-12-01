// frontend/lib/security-headers.mjs
// 前台安全標頭：CSP 依執行期 API origin 組成，其餘為靜態標頭清單。

import { resolveApiBaseUrl } from "./runtime-config.mjs";

const TURNSTILE_ORIGIN = "https://challenges.cloudflare.com";
const ECPAY_ORIGINS = ["https://payment-stage.ecpay.com.tw", "https://payment.ecpay.com.tw"];

/** 把 API 位址轉成 origin；無效值退回 resolveApiBaseUrl 的預設 */
export function apiOrigin(apiBaseUrl) {
  const resolved = resolveApiBaseUrl(apiBaseUrl, undefined);
  return new URL(resolved).origin;
}

/**
 * 組前台 CSP 字串。
 * @param {{ apiBaseUrl?: string | null, dev?: boolean }} [options]
 */
export function buildCsp({ apiBaseUrl, dev = false } = {}) {
  const scriptSrc = ["'self'", "'unsafe-inline'"];
  if (dev) scriptSrc.push("'unsafe-eval'");
  scriptSrc.push(TURNSTILE_ORIGIN);
  const directives = [
    ["default-src", "'self'"],
    ["script-src", scriptSrc.join(" ")],
    ["style-src", "'self' 'unsafe-inline'"],
    ["img-src", "'self' data: blob: https:"],
    ["font-src", "'self' data:"],
    ["connect-src", "'self' " + apiOrigin(apiBaseUrl)],
    ["frame-src", TURNSTILE_ORIGIN],
    ["form-action", "'self' " + ECPAY_ORIGINS.join(" ")],
    ["frame-ancestors", "'none'"],
    ["base-uri", "'self'"],
    ["object-src", "'none'"],
  ];
  return directives.map(([name, value]) => name + " " + value).join("; ");
}

/** 靜態安全標頭（供 next.config.mjs 的 headers() 使用） */
export const STATIC_SECURITY_HEADERS = Object.freeze([
  { key: "Strict-Transport-Security", value: "max-age=31536000" },
  { key: "X-Content-Type-Options", value: "nosniff" },
  { key: "X-Frame-Options", value: "DENY" },
  { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
]);
