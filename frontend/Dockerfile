# frontend/Dockerfile
# 三段式建置：deps 安裝依賴 → build 產出 standalone → runner 只帶執行所需檔案
# API 位址不在建置期寫入，執行期由環境變數 API_BASE_URL 經 /runtime-config.js 注入

FROM node:24-alpine@sha256:c20202e30389495313c0525dea9595a486ff2b09dda6bdf40bf95706e2498a54 AS deps
WORKDIR /app
COPY package.json package-lock.json .npmrc ./
RUN npm ci

FROM node:24-alpine@sha256:c20202e30389495313c0525dea9595a486ff2b09dda6bdf40bf95706e2498a54 AS build
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1
COPY --from=deps /app/node_modules ./node_modules
COPY . .
RUN npm run build

FROM node:24-alpine@sha256:c20202e30389495313c0525dea9595a486ff2b09dda6bdf40bf95706e2498a54 AS runner
# 執行期只需要 node：移除映像內建的 npm／npx／corepack／yarn，避免它們自帶的相依（如 undici）被弱點掃描擋下，也縮小攻擊面
RUN rm -rf /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/corepack /opt/yarn-* \
    /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack /usr/local/bin/yarn /usr/local/bin/yarnpkg
# 基底映像重建前先補上 openssl 修正（CVE-2026-124709，3.5.9-r2）；node:24-alpine 內建修正版後可移除
RUN apk upgrade --no-cache libssl3 libcrypto3
# 基底映像重建前先補上 busybox 修正（CVE-2026-140044，1.37.0-r32）；node:24-alpine 內建修正版後可移除
RUN apk upgrade --no-cache busybox busybox-binsh ssl_client
WORKDIR /app
ENV NODE_ENV=production \
    NEXT_TELEMETRY_DISABLED=1 \
    HOSTNAME=0.0.0.0 \
    PORT=3000
COPY --from=build --chown=node:node /app/.next/standalone ./
COPY --from=build --chown=node:node /app/.next/static ./.next/static
COPY --from=build --chown=node:node /app/public ./public
USER node
EXPOSE 3000
CMD ["node", "server.js"]
