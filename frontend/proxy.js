// frontend/proxy.js
// 在頁面回應加 Content-Security-Policy；API origin 於執行期由 API_BASE_URL 決定，同一映像在各環境都正確。

import { NextResponse } from "next/server";
import { buildCsp } from "./lib/security-headers.mjs";
import { resolveApiBaseUrl } from "./lib/runtime-config.mjs";

export function proxy() {
  const apiBaseUrl = resolveApiBaseUrl(process.env.API_BASE_URL, process.env.NEXT_PUBLIC_API_BASE_URL);
  const res = NextResponse.next();
  res.headers.set(
    "Content-Security-Policy",
    buildCsp({ apiBaseUrl, dev: process.env.NODE_ENV !== "production" }),
  );
  return res;
}

export const config = {
  matcher: ["/((?!_next/static|_next/image|assets/).*)"],
};
