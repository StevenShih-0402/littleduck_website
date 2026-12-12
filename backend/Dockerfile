# backend/Dockerfile
# multi-stage 建置：golang:1.26 編譯 → alpine 最小映像執行，組態僅由環境變數注入
# 執行階段以非 root（UID/GID 10001）執行；服務不寫檔、不綁特權埠（見 SDP-211）

# ── build stage ─────────────────────────────────
FROM golang:1.26-alpine@sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd AS builder

WORKDIR /app

# 先複製 go.mod / go.sum 以利用 layer cache
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /server ./cmd/server

# ── run stage ───────────────────────────────────
FROM alpine:3.21@sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab

RUN apk add --no-cache ca-certificates tzdata
# 基底映像重建前先補上 busybox 修正（CVE-2026-140044，1.37.0-r15）；alpine:3.21 內建修正版後可移除
RUN apk upgrade --no-cache busybox busybox-binsh ssl_client

# 固定 UID/GID 10001 的系統使用者，無登入 shell、無家目錄
RUN addgroup -S -g 10001 app && adduser -S -u 10001 -G app -H -s /sbin/nologin app

COPY --from=builder /server /server

USER 10001:10001

EXPOSE 8080

ENTRYPOINT ["/server"]
