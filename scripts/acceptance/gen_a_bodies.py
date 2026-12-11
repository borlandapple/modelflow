# -*- coding: utf-8 -*-
"""生成 A 用例的 50 个请求体（UTF-8 源文件 + ensure_ascii 转义，
彻底绕开 Windows shell/码页对中文的污染）。输出目录由 argv[1] 指定。"""
import json, os, sys

simple = ["你好", "今天星期几？", "讲个笑话", "翻译：hello world", "用一句话解释 HTTP",
          "推荐一本书", "帮我写个请假条标题", "什么是 API", "说声谢谢怎么说更正式", "1+1 等于几"] * 3

medium = [
    "写一个 Python 函数计算斐波那契数列并解释复杂度",
    "总结下面这段会议纪要要点：项目延期两周，测试覆盖率 68%，下周修复登录 bug。列出三条行动项",
    "比较 REST 和 GraphQL 的优劣，输出一个 Markdown 表格",
    "这段代码有什么问题：func main() { ch := make(chan int); <-ch }（Go）",
    "为电商系统设计缓存策略，考虑穿透、雪崩、击穿三类场景",
    "把这段日志按严重程度分类：ERROR db timeout / WARN slow query / INFO started / ERROR oom",
    "解释 TCP 三次握手，并给出一个丢包场景的分析",
    "写一个 SQL 查询：每个租户本月消费 top3 模型，含占比",
    "评审这段提示词是否有歧义：尽快处理这个比较重要的问题并反馈",
    "给定嵌套结构 a=[1,2] 与 b 内含 c=3，统计所有数字之和",
    "为 CLI 工具写 usage 帮助文本，子命令有 init/build/deploy",
    "将下列指标换算成同比：Q3 收入 120 万（去年 Q3 100 万），成本 80 万（去年 70 万）",
    "写一个正则匹配中国手机号并解释每一段",
    "总结鲁迅《故乡》的主题思想，300 字以内",
    "设计一个幂等的支付回调接口，说明字段和状态机",
]

complex_ = [
    "请实现一个完整的 Go 分布式限流器：支持令牌桶与滑动窗口两种算法，要求包含单元测试（testing 包）、benchmark、README 文档，代码需处理并发 race 并使用 context 传播取消信号。另外输出 JSON 格式的性能对比数据：step 1 设计, step 2 编码, step 3 测试, step 4 文档",
    "为下面的遗留订单系统写迁移方案并逐步执行规划：第一步盘点 50 万行 orders 表与 12 个下游依赖，第二步设计双写灰度方案（1%/10%/50%/100% 四档，每档观察指标与回滚条件），第三步编写数据校验脚本（行数+金额 checksum+抽样字段 diff），第四步输出割接 runbook 含时间窗、值班、回滚决策树。请以 JSON Schema 规定的结构输出所有步骤。",
    "分析这段崩溃栈并给出根因、修复补丁（完整可编译的 Go 代码含回归测试）与影响面评估报告：panic: runtime error: invalid memory address [recovered] goroutine 44 app.(*Worker).process…… 同时对比三种修复策略的性能差异，输出 markdown 表格与 JSON 指标。",
] * 2

lines = (simple + medium + complex_)[:50]
outdir = sys.argv[1]
os.makedirs(outdir, exist_ok=True)
for i, text in enumerate(lines, 1):
    body = {"model": "auto", "messages": [{"role": "user", "content": text}]}
    with open(os.path.join(outdir, f"req-{i:02d}.json"), "w", encoding="utf-8") as f:
        # ensure_ascii=True → 请求体纯 ASCII（\uXXXX），curl 按文件字节直发不受码页影响
        f.write(json.dumps(body))
print(len(lines))
