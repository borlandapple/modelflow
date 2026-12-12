ModelFlow AI — macOS 一键启动包 v{VERSION}
============================================
版本：{VERSION}（Apple Silicon / Intel 双架构通用二进制）

【安装：拖进 Applications】
1. 打开本 DMG，把 ModelFlow.app 拖到 Applications（DMG 里已放好快捷方式）。
2. 首次运行：在 Applications 里右键 ModelFlow → 「打开」，在弹窗里再点「打开」。
   （应用未做 Apple 开发者签名，首次需要这一步放行；之后双击即可。）
3. 安装 Docker Desktop for Mac 并启动，等菜单栏鲸鱼图标变绿：
   https://www.docker.com/products/docker-desktop/
4. 双击 ModelFlow.app。稍等会自动打开浏览器进入管理后台。
   登录账号：admin@modelflow.local   密码：admin123

【你要知道的】
- 首次启动需要联网下载 PostgreSQL 镜像（约 100MB，仅第一次）。
- 随 app 同时拉起 api 与 worker：结算补偿、质量画像重算、告警通知、
  代码沙箱作业均由后台 worker 处理。
- 管理后台:  http://localhost:8080/
- API 地址:  http://localhost:8080/v1/chat/completions
  请求里 model 填 "auto" 即用智能路由。

【状态文件在哪】
macOS 上 .env 与 launcher.log 不放在 app 包内（避免升级/拖移时丢失），
而是放在：
  ~/Library/Application Support/ModelFlow/
    ├── .env          端口、口令、加密主密钥、JWT 密钥都在这里
    └── launcher.log  api 与 worker 的运行日志
升级：用新版本 ModelFlow.app 覆盖 Applications 里的旧版即可，状态文件自动沿用，
已加密的 Provider 密钥不会失效。

【停止服务】
双击本 DMG 里的「停止 ModelFlow.command」即可（推荐，会一并停止 api 与 worker）。
若DMG 已卸载，也可在「活动监视器」里结束 modelflow-start 进程，
它收到终止信号后会一并停掉子进程。

【端口被占用怎么办】
用文本编辑打开 ~/Library/Application Support/ModelFlow/.env，加一行：
  MOMELFLOW_SERVER_ADDR=:9090
改完重新启动 app，浏览器访问 http://localhost:9090/ 。

【内网/无网首次启动失败（下载镜像失败）】
在有网的机器上导出镜像，拷到目标机执行：
  docker save -o postgres16.tar postgres:16-alpine
  docker load -i postgres16.tar
然后重新双击 app。

【要验证 model=auto 智能路由】
管理后台本身不需要 Ollama；但 /v1/chat/completions 需要本机有推理模型。
安装 Ollama 并执行：
  ollama pull qwen3.5:9b
或在管理后台「模型管理」里启用本机已有的模型（ID 必须与 ollama list 完全一致）。

【安全提醒】
admin123 与默认数据库口令仅限本机体验。开放给他人前请修改
~/Library/Application Support/ModelFlow/.env 中的口令。

完整文档见仓库 docs/15-user-guide/ 与 docs/HELP.md。
