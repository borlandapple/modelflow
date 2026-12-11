ModelFlow AI — Windows 一键启动包 v{VERSION}
==============================================
版本：{VERSION}（本次为该版本内的累积更新；构建日期与文件哈希见仓库 README.md）
本次改动：
  · 新增 Provider：火山、阿里云百炼、智谱 GLM、Kimi、MiniMax、百度千帆、腾讯混元各按量/订阅类型；
    另加 Anthropic 官方 API（出站走原生 /v1/messages，首个非 OpenAI 兼容云 Provider）。
    同平台各计费模式的 Key 不可混用（MiniMax 按量与 M Plan 主机相同但 Key 身份不同）。
  · 新增按量 Provider：火山方舟按量、硅基流动、Google Gemini、xAI Grok、OpenRouter、小米 MiMo；
    其余长尾服务商可在 Provider 管理页选 openai_compatible 手填官方端点。
  · 价格可按「元/百万 Token」录入，并支持缓存命中单独计价；迁移补齐至 0048。
  · 可靠性：Provider 出站 429/超时/5xx 自动退避重试（尊重 Retry-After）；流式 include_usage；
    可选开启精确响应缓存（命中不计费）与全局并发闸门（超限 503 + Retry-After，默认关闭）。
  · 路由：决策日志结构化记录评分/置信度/信号明细，可上报人工纠正并查误判率；
    可选开启 UCB 在线学习（默认关闭，锁定模型直通，可随时关掉回滚）。
  · 对外提供 Anthropic 兼容端点 POST /v1/messages（x-api-key），Claude Code 等客户端可直接接入。
  · 智能路由：复杂度四级、简单代码留本地/复杂代码升云、策略需发布才生效、云推理关闭思考避免空输出。
  · 质量与界面：六维评分 + Judge 可选、质量页显示模型名、侧边栏分组与折叠动画、帮助页重写美化。
  · 运维：已吊销 API Key 可永久删除（历史保留）、文档按实现全量校对。
  完整变更见仓库 CHANGELOG.md。

【你要做的只有两步】
1. 安装 Docker Desktop（免费的"容器"工具，装一次就够）：
   https://www.docker.com/products/docker-desktop/
   安装后启动它，等右下角/托盘的小鲸鱼变成绿色（Running）。
2. 双击本目录里的  modelflow-start.exe
   稍等片刻会自动打开浏览器，进入管理后台。
   登录账号：admin@modelflow.local   密码：admin123

首次启动需要联网下载数据库镜像（约 100MB，仅第一次）。
之后每次开机只要双击即可，数据都存在本机，不会丢。

【常用信息】
- 本一键包随启动器同时拉起 api 与 worker：结算补偿、质量画像重算、告警通知、
  代码沙箱作业均由后台 worker 处理，无需额外配置。
- 管理后台:  http://localhost:8080/
- API 地址:  http://localhost:8080/v1/chat/completions
  请求里 model 填 "auto" 就能用智能路由（详见在线文档"使用指南"）
- 日志:      modelflow-start.exe 同目录 launcher.log

【停止 / 重启】
- 在启动器窗口按回车键或 Ctrl+C 退出：api 与 worker 会一并停止。
- 异常情况下可强制结束：taskkill /IM modelflow-api.exe /F
  与 taskkill /IM modelflow-worker.exe /F
- 下次再双击 modelflow-start.exe 即可恢复（数据保留）。

【端口被占用怎么办】
用记事本在本目录新建 .env 文件，写一行：
  MOMELFLOW_SERVER_ADDR=:9090
再双击启动器，浏览器改访问 http://localhost:9090/

【内网/无网环境首次启动失败（下载镜像失败）】
在有网的机器上导出镜像文件，拷到目标机执行：
  docker save -o postgres16.tar postgres:16-alpine
  docker load -i postgres16.tar
然后重新双击启动器。

【要验证 model=auto 智能路由】
管理后台本身不需要 Ollama；但 /v1/chat/completions 需要本机有推理模型。
默认已注册并启用 qwen3.5:9b（2026-11-25 实测可用）。若你的 Ollama 里没有它，请先安装 Ollama 并执行：
  ollama pull qwen3.5:9b
也可以在管理后台「模型管理」里启用你本机已有的模型（注意外部模型 ID 必须与 ollama list 完全一致）。

【安全提醒】
admin123 与默认数据库口令仅限本机体验。若要开放给他人访问，
请编辑 .env 修改 MOMELFLOW_DATABASE_PASSWORD 与管理员口令。

【升级/重新解压时请勿丢密钥】
本目录 .env 里的 MOMELFLOW_CRYPTO_MASTER_KEY 用来加密 Provider（如火山）的 API Key。
重新解压新包时请先把旧目录的 .env 拷回新目录；即使忘了，启动器也会按数据库身份
从用户配置目录（%APPDATA%\ModelFlow\master-*.key）自动恢复，避免"连接测试 401"。

在线文档：解包后的仓库 docs/15-user-guide/ 目录（或联系管理员获取）。
