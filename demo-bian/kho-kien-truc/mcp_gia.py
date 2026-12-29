#!/usr/bin/env python3
"""MCP kho kiến trúc GIẢ, đọc kho-kien-truc.json. Tên tool và tên trường là phỏng đoán, không phải của hệ thống thật.

Chạy riêng để thử tay: KHO_KIEN_TRUC_TOKEN=... python3 mcp_gia.py    (http://127.0.0.1:8091/mcp)
"""
import json
import os
import sys
import uuid
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

PAGE = 40
TOOLS = [{"name": n, "description": d, "inputSchema": {"type": "object", "properties": {"cursor": {"type": "string"}}}}
         for n, d in [("list_applications", "Danh mục ứng dụng kèm domain và đơn vị sở hữu"),
                      ("list_integrations", "Quan hệ gọi nhau giữa các ứng dụng")]]


def serve(data, token, port=0):
    """data là dict có applications và integrations; sửa dict này để giả lập nguồn thay đổi."""
    sessions = set()

    class H(BaseHTTPRequestHandler):
        def reply(self, code, obj=None, **headers):
            body = b"" if obj is None else f"event: message\ndata: {json.dumps(obj, ensure_ascii=False)}\n\n".encode()
            self.send_response(code)
            for k, v in {"Content-Type": "text/event-stream", "Content-Length": len(body), **headers}.items():
                self.send_header(k.replace("_", "-"), str(v))
            self.end_headers()
            self.wfile.write(body)

        def do_POST(self):
            msg = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
            if self.headers.get("Authorization") != "Bearer " + token:
                return self.reply(401)
            if "id" not in msg:
                return self.reply(202)
            ok = lambda r, **h: self.reply(200, {"jsonrpc": "2.0", "id": msg["id"], "result": r}, **h)  # noqa: E731
            if msg["method"] == "initialize":
                sid = uuid.uuid4().hex
                sessions.add(sid)
                return ok({"protocolVersion": "2025-06-18", "capabilities": {"tools": {}},
                           "serverInfo": {"name": "kho-kien-truc-gia", "version": "0"}}, Mcp_Session_Id=sid)
            if self.headers.get("Mcp-Session-Id") not in sessions:
                return self.reply(404)
            if msg["method"] == "tools/list":
                return ok({"tools": TOOLS})
            key = {"list_applications": "applications", "list_integrations": "integrations"}[msg["params"]["name"]]
            at = int(msg["params"].get("arguments", {}).get("cursor") or 0)
            rows, out = data[key], {"items": data[key][at:at + PAGE], "total": data.get("total_" + key, len(data[key]))}
            if at + PAGE < len(rows):
                out["next_cursor"] = str(at + PAGE)
            ok({"content": [{"type": "text", "text": json.dumps(out, ensure_ascii=False)}]})

        def log_message(self, *a):
            pass

    return ThreadingHTTPServer(("127.0.0.1", port), H)


if __name__ == "__main__":
    if not os.environ.get("KHO_KIEN_TRUC_TOKEN"):
        sys.exit("đặt biến KHO_KIEN_TRUC_TOKEN trước")
    src = json.loads((Path(__file__).resolve().parent / "kho-kien-truc.json").read_text(encoding="utf-8"))
    print("MCP kho kiến trúc giả: http://127.0.0.1:8091/mcp", flush=True)
    serve(src, os.environ["KHO_KIEN_TRUC_TOKEN"], 8091).serve_forever()
