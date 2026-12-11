#!/usr/bin/env python
"""E2E-E：官方 OpenAI SDK 直连 ModelFlow Gateway（非流式 + 流式 + model=auto）。"""
import os
import sys

BASE = os.environ.get("ACC_BASE", "http://localhost:18080/v1")
ACC_KEY = os.environ.get("ACC_KEY", "mf_acc_key_7d3f1a9c5b8e2d6a4c0f7b1e9d3a5c7f")

try:
    from openai import OpenAI
except ImportError:
    print("  openai SDK not installed -> SKIP")
    sys.exit(3)

client = OpenAI(base_url=BASE, api_key=ACC_KEY)
failures = []

# 1. 非流式（显式模型走 acc mock）
r = client.chat.completions.create(
    model="acc-json", messages=[{"role": "user", "content": "SDK 非流式测试"}]
)
if not r.choices or "answer" not in (r.choices[0].message.content or ""):
    failures.append(f"non-stream content: {r.choices[0].message.content!r}")

# 2. 流式
stream = client.chat.completions.create(
    model="acc-text", messages=[{"role": "user", "content": "SDK 流式测试"}], stream=True
)
joined_parts = []
for chunk in stream:
    for c in (chunk.choices or []):
        if c.delta and c.delta.content:
            joined_parts.append(c.delta.content)
joined = "".join(joined_parts)

if "验收" not in joined:
    failures.append(f"stream content: {joined!r}")

# 3. model=auto 路由
r = client.chat.completions.create(
    model="auto", messages=[{"role": "user", "content": "SDK auto 路由测试"}]
)
if not r.choices or not r.choices[0].message.content:
    failures.append("auto returned empty")
if getattr(r, "model", "") == "auto":
    failures.append("response.model should echo resolved model, got 'auto'")

if failures:
    print("  " + "; ".join(failures))
    sys.exit(1)
print(f"  sdk ok: non-stream/stream/auto all passed, auto resolved model={r.model}")
sys.exit(0)
