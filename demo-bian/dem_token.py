#!/usr/bin/env python3
"""Cộng token từng bước của một lần chạy demo, đọc từ nhật ký phiên của Claude Code.   python3 dem_token.py [sdlc-tra-soat-the]"""
import json
import re
import sys
from collections import Counter, defaultdict
from datetime import datetime
from pathlib import Path

from gia_lap import HERE

RUN = sys.argv[1] if len(sys.argv) > 1 else "sdlc-tra-soat-the"
KEYS = {"input_tokens": "vao_moi", "cache_creation_input_tokens": "vao_ghi_cache", "cache_read_input_tokens": "vao_doc_cache", "output_tokens": "ra"}
prefix = re.sub(r"[^A-Za-z0-9]", "-", str(HERE / RUN)) + "-"
steps, span = defaultdict(Counter), defaultdict(list)
for f in (Path.home() / ".claude" / "projects").glob(prefix + "*/*.jsonl"):
    seen, first, ts = {}, None, []
    for line in f.open(encoding="utf-8"):
        e = json.loads(line)
        m = e.get("message") or {}
        if e.get("timestamp"):
            ts.append(datetime.fromisoformat(e["timestamp"].replace("Z", "+00:00")))
        if e.get("type") == "user" and first is None:
            first = m["content"] if isinstance(m["content"], str) else json.dumps(m["content"], ensure_ascii=False)
        if e.get("type") == "assistant" and m.get("usage"):
            seen[m["id"]] = m["usage"]
    first = first or ""
    who = ("dev" if first.startswith("Repo được giao") else "tester" if first.startswith("Repo:") else "reviewer" if first.startswith("Yêu cầu:")
           else "tài liệu" if first.startswith("Các team") else "ops" if first.startswith("Khách gọi lên") else
           "architect (chốt lại)" if first.startswith("Thiết kế:") else "architect" if "Tiêu chí chấp nhận" in first else "BA")
    c = steps[who]
    c["phien"] += 1
    c["loi_goi_llm"] += len(seen)
    for u in seen.values():
        for k, v in KEYS.items():
            c[v] += u.get(k) or 0
    span[who] += ts
total = Counter()
out = {}
for who, c in sorted(steps.items(), key=lambda x: min(span[x[0]])):
    total += c
    out[who] = {**c, "vao": c["vao_moi"] + c["vao_ghi_cache"] + c["vao_doc_cache"], "giay": round((max(span[who]) - min(span[who])).total_seconds())}
out["tổng"] = {**total, "vao": total["vao_moi"] + total["vao_ghi_cache"] + total["vao_doc_cache"]}
print(json.dumps(out, ensure_ascii=False, indent=None).replace("}, ", "},\n "))
