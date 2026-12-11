# P1-2 Go 代码沙箱执行镜像。
# 仅提供固定 Go 工具链；不得包含任何生产密钥、数据库凭证或 Docker CLI。
FROM golang:1.22-alpine

USER 65532:65532
ENV HOME=/tmp \
    GOCACHE=/tmp/gocache \
    GOMODCACHE=/tmp/gomodcache \
    GOPROXY=off \
    GOTOOLCHAIN=local \
    GOFLAGS=-mod=mod
WORKDIR /sandbox

# 编译依赖只能来自随作业挂载的只读源码；禁止在线拉包。
