# -*- coding: utf-8 -*-
"""D 用例响应断言。RESP=<path> 环境变量指向响应 JSON。退出码 0=PASS。"""
import json, os, sys

d = json.load(open(os.environ["RESP"], encoding="utf-8"))
assert d.get("code") == "OK", f"envelope: {d.get('code')}"
data = d["data"]
orig = next(m for m in data["original_messages"] if m["role"] == "system")["content"]
opt = next(m for m in data["optimized_messages"] if m["role"] == "system")["content"]
v = data["validation"]

checks = [
    ("validation passed", v["passed"] is True),
    ("code fence preserved", "func Charge(ctx context.Context, amount int64) error {" in opt),
    ("numbers preserved", all(t in opt for t in ["3000", "200"])),
    ("savings_ratio > 0", data["stats"]["savings_ratio"] > 0),
    ("tokens reduced", data["stats"]["optimized_tokens"] < data["stats"]["original_tokens"]),
    ("protected fragments recorded", data["stats"]["protected_fragments"] >= 1),
    ("no mojibake U+FFFD", chr(65533) not in opt and chr(65533) not in orig),
]
bad = [n for n, ok in checks if not ok]
print("  " + "; ".join(f"{n}={'OK' if ok else 'BAD'}" for n, ok in checks))
sys.exit(1 if bad else 0)
