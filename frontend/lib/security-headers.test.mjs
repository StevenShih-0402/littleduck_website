// frontend/lib/security-headers.test.mjs
import { test } from "node:test";
import assert from "node:assert/strict";
import { buildCsp, apiOrigin, STATIC_SECURITY_HEADERS } from "./security-headers.mjs";

function directive(csp, name) {
  const part = csp.split("; ").find((d) => d.startsWith(name + " "));
  return part ? part.slice(name.length + 1) : null;
}

test("CSP：各指令", () => {
  const csp = buildCsp({ apiBaseUrl: "https://api.example.com" });
  assert.equal(directive(csp, "default-src"), "'self'");
  assert.equal(directive(csp, "script-src"), "'self' 'unsafe-inline' https://challenges.cloudflare.com");
  assert.equal(directive(csp, "style-src"), "'self' 'unsafe-inline'");
  assert.equal(directive(csp, "img-src"), "'self' data: blob: https:");
  assert.equal(directive(csp, "font-src"), "'self' data:");
  assert.equal(directive(csp, "frame-src"), "https://challenges.cloudflare.com");
  assert.equal(
    directive(csp, "form-action"),
    "'self' https://payment-stage.ecpay.com.tw https://payment.ecpay.com.tw",
  );
  assert.equal(directive(csp, "frame-ancestors"), "'none'");
  assert.equal(directive(csp, "base-uri"), "'self'");
  assert.equal(directive(csp, "object-src"), "'none'");
});

test("CSP：connect-src 帶執行期 API origin（去路徑與斜線）", () => {
  const csp = buildCsp({ apiBaseUrl: "https://api.example.com/v1/" });
  assert.equal(directive(csp, "connect-src"), "'self' https://api.example.com");
});

test("CSP：無效 API 位址退回預設", () => {
  for (const v of [undefined, null, "", "javascript:alert(1)", "nope"]) {
    assert.equal(directive(buildCsp({ apiBaseUrl: v }), "connect-src"), "'self' http://localhost:8080", String(v));
  }
  assert.equal(apiOrigin("http://localhost:8080"), "http://localhost:8080");
});

test("CSP：只有開發模式有 unsafe-eval", () => {
  assert.ok(!buildCsp({ apiBaseUrl: "https://a.test" }).includes("'unsafe-eval'"));
  assert.ok(!buildCsp({ apiBaseUrl: "https://a.test", dev: false }).includes("'unsafe-eval'"));
  assert.ok(directive(buildCsp({ apiBaseUrl: "https://a.test", dev: true }), "script-src").includes("'unsafe-eval'"));
});

test("靜態標頭清單", () => {
  const map = Object.fromEntries(STATIC_SECURITY_HEADERS.map((h) => [h.key, h.value]));
  assert.equal(map["Strict-Transport-Security"], "max-age=31536000");
  assert.equal(map["X-Content-Type-Options"], "nosniff");
  assert.equal(map["X-Frame-Options"], "DENY");
  assert.equal(map["Referrer-Policy"], "strict-origin-when-cross-origin");
});
