# -*- coding: utf-8 -*-
r"""生成 D 用例优化请求体（unicode 转义为纯 ASCII）。用法: python gen_d_body.py <out.json>"""
import json, sys

system = (
    "你是支付网关运维助手。严格按以下规则回答。\n\n"
    "参考实现：\n```go\nfunc Charge(ctx context.Context, amount int64) error {\n\treturn nil\n}\n```\n"
    "超时上限固定为 3000ms，重试 3 次，退避基数 200ms。\n"
    + ("重要：遇到问题请及时反馈，遇到问题请及时反馈。\n" * 40)
)
payload = {
    "request_id": "acceptance-d-001",
    "messages": [
        {"role": "system", "content": system},
        {"role": "user", "content": "支付回调超时如何排查？"},
    ],
    "options": {"optimize_system": True, "intelligent_optimize": False, "min_size_ratio": 0.05},
}
with open(sys.argv[1], "w", encoding="utf-8") as f:
    f.write(json.dumps(payload))
