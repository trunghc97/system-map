"""Đọc kho kiến trúc qua MCP và đổi về một dạng cố định cho dong_bo.py.

Khi nối với kho kiến trúc thật, chỉ cần sửa hàm read(): tên tool, tên trường, cách phân trang.
"""
import json
import urllib.request


class MCP:
    """Client MCP qua HTTP, tối thiểu: đủ cho server trả JSON hoặc SSE, có hoặc không có phiên."""

    def __init__(self, url, token):
        self.url, self.n = url, 0
        self.head = {"Content-Type": "application/json", "Accept": "application/json, text/event-stream",
                     "Authorization": "Bearer " + token}
        r = self.rpc("initialize", {"protocolVersion": "2025-06-18", "capabilities": {},
                                    "clientInfo": {"name": "system-map-dong-bo", "version": "1"}})
        self.head["MCP-Protocol-Version"] = r["protocolVersion"]
        self.post({"jsonrpc": "2.0", "method": "notifications/initialized"})

    def post(self, msg):
        with urllib.request.urlopen(urllib.request.Request(self.url, json.dumps(msg).encode(), self.head), timeout=30) as r:
            if r.headers.get("Mcp-Session-Id"):
                self.head["Mcp-Session-Id"] = r.headers["Mcp-Session-Id"]
            return r.headers.get("Content-Type", ""), r.read().decode()

    def rpc(self, method, params):
        self.n += 1
        kind, body = self.post({"jsonrpc": "2.0", "id": self.n, "method": method, "params": params})
        if "event-stream" in kind:
            events = ["\n".join(x[5:].lstrip() for x in e.splitlines() if x.startswith("data:"))
                      for e in body.replace("\r\n", "\n").split("\n\n")]
            r = next(m for m in map(json.loads, filter(None, events)) if m.get("id") == self.n)
        else:
            r = json.loads(body)
        if "error" in r:
            raise ValueError(f"{method}: {r['error']}")
        return r["result"]

    def call(self, tool, **args):
        r = self.rpc("tools/call", {"name": tool, "arguments": args})
        text = "".join(c.get("text", "") for c in r.get("content", []))
        if r.get("isError"):
            raise ValueError(f"{tool}: {text[:300]}")
        return r.get("structuredContent") or json.loads(text)


def pages(mcp, tool):
    rows, cursor = [], None
    while True:
        r = mcp.call(tool, **({"cursor": cursor} if cursor else {}))
        rows += r["items"]
        cursor = r.get("next_cursor")
        if not cursor:
            break
    if len(rows) != r.get("total", len(rows)):  # thà dừng còn hơn đẩy lên một bản thiếu
        raise ValueError(f"{tool}: nhận {len(rows)} trên {r['total']} dòng")
    if not rows:
        raise ValueError(f"{tool}: không có dòng nào")
    return rows


def read(url, token):
    """Trả (apps, flows): apps = {mã: {...}}, flows = {(mã gọi, mã được gọi)}."""
    mcp = MCP(url, token)
    apps = {}
    for a in pages(mcp, "list_applications"):
        if a["id"] in apps:
            raise ValueError(f"mã ứng dụng {a['id']} bị trùng")
        apps[a["id"]] = {"name": a["name"], "desc": a["description"], "area": a["business_area"], "domain": a["business_domain"],
                         "sd": a.get("service_domain", ""), "owner": a["owner"], "retired": a["status"] == "RETIRED",
                         "updated": a["updated_at"]}
    return apps, {(f["source"], f["target"]) for f in pages(mcp, "list_integrations")}
