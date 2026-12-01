// frontend/next.config.mjs
// Next.js 設定檔：啟用 React Strict Mode；output standalone 供 Docker 映像只帶執行所需檔案；
// 關閉 X-Powered-By 並加上靜態安全標頭（CSP 因需執行期 API origin，由 proxy.js 加）

import { STATIC_SECURITY_HEADERS } from "./lib/security-headers.mjs";

/** @type {import('next').NextConfig} */
const nextConfig = {
  reactStrictMode: true,
  output: "standalone",
  poweredByHeader: false,
  async headers() {
    return [{ source: "/:path*", headers: STATIC_SECURITY_HEADERS.map((h) => ({ ...h })) }];
  },
};

export default nextConfig;
