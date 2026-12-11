# Multi-stage Dockerfile for ModelFlow API Server.
# vendor 模式构建：无需网络下载 Go 依赖（vendor/ 由 go mod vendor 生成并入库）。
FROM golang:1.22-alpine AS builder

WORKDIR /src

# 依赖层（vendor 完整锁定）先拷贝，源码变化不触发依赖重建。
# 注意：vendor 必须显式拷贝到 ./vendor（`COPY vendor/ ./` 会把内容摊平到根目录）。
COPY go.mod go.sum ./
COPY vendor ./vendor
COPY cmd/ cmd/
COPY internal/ internal/
COPY pkg/ pkg/

ENV CGO_ENABLED=0 GOOS=linux
RUN go build -mod=vendor -ldflags="-s -w" -o /out/modelflow-api ./cmd/api && \
    go build -mod=vendor -ldflags="-s -w" -o /out/modelflow-migrate ./cmd/migrate

FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata wget \
    && adduser -D -H -s /bin/false appuser

WORKDIR /app
COPY --from=builder /out/modelflow-api .
COPY --from=builder /out/modelflow-migrate .
COPY migrations/ ./migrations/

RUN chown -R appuser:appuser /app
USER appuser

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://127.0.0.1:8080/health || exit 1

ENTRYPOINT ["/app/modelflow-api"]
