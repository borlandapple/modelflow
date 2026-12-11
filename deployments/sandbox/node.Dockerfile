# P1-2 Node/TypeScript 代码沙箱执行镜像。
FROM node:20-alpine

# 固定 TypeScript 版本，避免使用 latest；该依赖在镜像构建期安装，运行期无网络。
RUN npm install -g typescript@5.4.5

USER 65532:65532
ENV HOME=/tmp npm_config_cache=/tmp/npm-cache
WORKDIR /sandbox
