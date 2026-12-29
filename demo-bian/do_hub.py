#!/usr/bin/env python3
"""Đo bộ nhớ và tốc độ phản hồi của hub 8080 (cần chay_hub.py đang chạy). Không dùng LLM.   python3 do_hub.py"""
import json
import statistics
import subprocess
import time
import urllib.request
from concurrent.futures import ThreadPoolExecutor

from chay_hub import HERE, URL, load_tokens

TOKEN = load_tokens()["RISK_TOKEN"]
CALLS = [("resolve_repo", {"task": "Khách gửi tra soát giao dịch thẻ tín dụng trên app mobile"}),
         ("get_repo", {"repo_id": "cards/card-case"}),
         ("get_dependencies", {"repo_id": "cards/credit-card"}),
         ("search_knowledge", {"query": "quá hạn tra soát thẻ trả mã lỗi nào"}),
         ("get_system_overview", {})]


def call(tool, args):
    req = urllib.request.Request(URL + "/mcp", json.dumps({"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": tool, "arguments": args}}).encode(),
                                 {"Authorization": "Bearer " + TOKEN, "Content-Type": "application/json", "Accept": "application/json, text/event-stream"})
    t = time.perf_counter()
    body = urllib.request.urlopen(req, timeout=30).read()
    ms = (time.perf_counter() - t) * 1000
    if json.loads(body)["result"].get("isError"):
        raise SystemExit(f"{tool} báo lỗi")
    return ms, len(body)


def ram():
    pid = subprocess.run(["lsof", "-tiTCP:8080", "-sTCP:LISTEN"], capture_output=True, text=True).stdout.split()[0]
    return int(subprocess.run(["ps", "-o", "rss=", "-p", pid], capture_output=True, text=True).stdout) / 1024


def pct(xs, p):
    return sorted(xs)[min(len(xs) - 1, int(len(xs) * p))]


def main():
    out = {"ram_truoc_mb": round(ram(), 1), "tool": {}}
    for tool, args in CALLS:
        call(tool, args)
        r = [call(tool, args) for _ in range(200)]
        ms = [x[0] for x in r]
        out["tool"][tool] = {"trung_vi_ms": round(statistics.median(ms), 2), "p95_ms": round(pct(ms, .95), 2), "kb": round(r[0][1] / 1024, 1)}
    for n in (10, 50):
        jobs = [CALLS[i % len(CALLS)] for i in range(2000)]
        t = time.perf_counter()
        with ThreadPoolExecutor(n) as ex:
            ms = [x[0] for x in ex.map(lambda c: call(*c), jobs)]
        out[f"dong_thoi_{n}"] = {"loi_goi_moi_giay": round(len(jobs) / (time.perf_counter() - t)), "trung_vi_ms": round(statistics.median(ms), 1), "p95_ms": round(pct(ms, .95), 1)}
        out[f"ram_khi_{n}_mb"] = round(ram(), 1)
    time.sleep(20)
    out["ram_sau_20s_mb"] = round(ram(), 1)
    (HERE / "do-hub.json").write_text(json.dumps(out, ensure_ascii=False, indent=1), encoding="utf-8")
    print(json.dumps(out, ensure_ascii=False, indent=1))


if __name__ == "__main__":
    main()
