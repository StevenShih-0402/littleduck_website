# backend/Dockerfile
# multi-stage 建置：golang:1.26 編譯 → alpine 最小映像執行，組態僅由環境變數注入
# 執行階段以非 root（UID/GID 10001）執行；服務不寫檔、不綁特權埠（見 SDP-211）

# ── build stage ─────────────────────────────────
FROM golang:1.27-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS builder

WORKDIR /app

# 先複製 go.mod / go.sum 以利用 layer cache
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /server ./cmd/server

# ── run stage ───────────────────────────────────
FROM alpine:3.25@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc

RUN apk add --no-cache ca-certificates tzdata
# 基底映像重建前先補上 busybox 修正（CVE-2026-140044，1.37.0-r15）；alpine:3.21 內建修正版後可移除
RUN apk upgrade --no-cache busybox busybox-binsh ssl_client

# 固定 UID/GID 10001 的系統使用者，無登入 shell、無家目錄
RUN addgroup -S -g 10001 app && adduser -S -u 10001 -G app -H -s /sbin/nologin app

COPY --from=builder /server /server

USER 10001:10001

EXPOSE 8080

ENTRYPOINT ["/server"]
