# Multi-stage Dockerfile for ModelFlow Worker.
# vendor 模式构建，与 api.Dockerfile 共享依赖层缓存。
# Worker 消费 Outbox/Saga 补偿、质量画像重算、告警 Webhook 与代码沙箱作业；
# 指标端点 /metrics 默认 :9091（MOMELFLOW_METRICS_ENABLED 控制）。
# HEALTHCHECK 用进程存活判定，Prometheus 直接抓容器网络 worker:9091。
FROM golang:1.22-alpine AS builder

WORKDIR /src

# 注意：vendor 必须显式拷贝到 ./vendor（`COPY vendor/ ./` 会把内容摊平到根目录）。
COPY go.mod go.sum ./
COPY vendor ./vendor
COPY cmd/ cmd/
COPY internal/ internal/
COPY pkg/ pkg/

ENV CGO_ENABLED=0 GOOS=linux
RUN go build -mod=vendor -ldflags="-s -w" -o /out/modelflow-worker ./cmd/worker

FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata procps \
    && adduser -D -H -s /bin/false appuser

WORKDIR /app
COPY --from=builder /out/modelflow-worker .
EXPOSE 9091

RUN chown -R appuser:appuser /app
USER appuser

HEALTHCHECK --interval=30s --timeout=3s --retries=3 \
    CMD pgrep -f /app/modelflow-worker || exit 1

ENTRYPOINT ["/app/modelflow-worker"]
