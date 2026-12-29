#!/usr/bin/env python3
"""Giả lập một agent gọi system-map qua MCP, và một LLM giả để thử lệnh ask.

Chạy: python3 gia_lap.py   (sau khi đã chạy tao_demo.py)
"""
import json
import re
import subprocess
import sys
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

from tao_demo import TEAMS

HERE = Path(__file__).resolve().parent
BIN = str(HERE.parent / "bin" / "system-map")
CONFIG = HERE / "config.yaml"
failed = []


class MCP:
    def __init__(self):
        self.p = subprocess.Popen([BIN, "serve", "-config", str(CONFIG)], stdin=subprocess.PIPE,
                                  stdout=subprocess.PIPE, text=True, encoding="utf-8")
        self.n = 0
        self.request("initialize", {"protocolVersion": "2025-06-18", "capabilities": {},
                                    "clientInfo": {"name": "gia-lap", "version": "1"}})
        self.send({"method": "notifications/initialized"})

    def send(self, msg):
        self.p.stdin.write(json.dumps({"jsonrpc": "2.0", **msg}) + "\n")
        self.p.stdin.flush()

    def request(self, method, params):
        self.n += 1
        self.send({"id": self.n, "method": method, "params": params})
        while True:
            line = self.p.stdout.readline()
            if not line:
                sys.exit("system-map dừng bất ngờ")
            r = json.loads(line)
            if r.get("id") == self.n:
                if "error" in r:
                    sys.exit(f"{method}: {r['error']}")
                return r["result"]

    def call(self, tool, **args):
        r = self.request("tools/call", {"name": tool, "arguments": args})
        if r.get("isError"):
            sys.exit(f"{tool}: {r['content']}")
        return r["structuredContent"]


def check(title, ok, detail):
    print(f"{'ĐẠT ' if ok else 'SAI '} {title}\n      {detail}")
    if not ok:
        failed.append(title)


def scenarios():
    m = MCP()
    ws = HERE / "ws"

    o = m.call("get_system_overview")
    check("Toàn cảnh hệ thống", o["repo_total"] == sum(len(t[2]) for t in TEAMS.values()), f"{len(o['teams'])} team, {o['repo_total']} repo")

    for task, want in [("Thêm phí trả nợ trước hạn cho vay tiêu dùng", "lending/consumer-loan"),
                       ("Sửa luật chấm điểm giao dịch gian lận", "risk/fraud-evaluation"),
                       ("Đổi hạn mức chuyển tiền theo ngày", "payments/limit-service")]:
        r = m.call("resolve_repo", task=task)
        got = [c["repo_id"] for c in r["candidates"]]
        check(f"Tìm repo: {task}", got[:1] == [want], f"{r['status']}: {', '.join(got[:3])}")

    r = m.call("resolve_repo", task="Đổi hạn mức")
    got = [c["repo_id"] for c in r["candidates"]]
    check("Yêu cầu mơ hồ thì phải hỏi lại", r["status"] == "ambiguous", f"{r['status']}: {', '.join(got)}")

    r = m.call("get_repo", repo_id="limit-service")
    check("Tên repo trùng ở 2 team", r["status"] == "ambiguous", ", ".join(r.get("matches", [])))

    d = m.call("get_dependencies", repo_id="payments/payment-order")
    used = [x["repo_id"] for x in d["used_by"]]
    check("Đổi API payment-order ảnh hưởng ai", {"channels/retail-bff", "channels/corporate-portal"} <= set(used),
          f"bị ảnh hưởng: {', '.join(used)}")

    r = m.call("locate_repo", repo_id="payments/payment-order")
    wrong = [c["path"] for c in r.get("wrong_clones", [])]
    check("Tìm đúng bản clone, bỏ bản fork", r["status"] == "ok" and len(wrong) == 1,
          f"đúng: {r['clones'][0]['path']}\n      loại: {', '.join(wrong)}")

    r = m.call("where_am_i", path=str(ws / "ca-nhan/payment-order/src/Sample.java"))
    check("Đứng nhầm ở bản fork", r["status"] != "ok", r["status"])

    r = m.call("locate_repo", repo_id="payments/swift-gateway")
    check("Repo chưa clone", r["status"] == "not_cloned", r["status"])

    r = m.call("search_knowledge", query="PAY-504 nghĩa là gì")
    top = r["passages"][0] if r["passages"] else {}
    check("Tra mã lỗi trong tài liệu", "chuyen-tien" in top.get("source", ""), f"{top.get('source')} · {top.get('heading')}")

    m.p.terminate()


class FakeLLM(BaseHTTPRequestHandler):
    """Không phải model thật: chép lại nguồn đầu tiên nhận được, kèm trích dẫn [1]."""

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        src = re.search(r"NGUỒN \[1\][^\n]*\n(.*?)\n\n", body["messages"][-1]["content"], re.S)
        text = f"(LLM giả) {src.group(1) if src else ''} [1]"
        out = json.dumps({"choices": [{"message": {"content": text}}]}).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(out)

    def log_message(self, *a):
        pass


def ask():
    srv = HTTPServer(("127.0.0.1", 0), FakeLLM)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    with tempfile.NamedTemporaryFile("w", suffix=".yaml", encoding="utf-8") as f:
        f.write(CONFIG.read_text(encoding="utf-8")
                + f"llm:\n  base_url: http://127.0.0.1:{srv.server_port}/v1\n  model: gia\n")
        f.flush()
        out = subprocess.run([BIN, "ask", "-config", f.name, "PAY-504 nghĩa là gì"],
                             capture_output=True, text=True, encoding="utf-8").stdout
    srv.shutdown()
    check("Lệnh ask qua LLM giả", "[ok]" in out, out.strip().replace("\n", "\n      "))


if __name__ == "__main__":
    scenarios()
    ask()
    print(f"\n{'Tất cả kịch bản đạt.' if not failed else f'{len(failed)} kịch bản sai.'}")
    sys.exit(1 if failed else 0)
