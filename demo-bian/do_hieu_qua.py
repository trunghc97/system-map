#!/usr/bin/env python3
"""So sánh cùng một model Claude trả lời 8 câu hỏi theo ba cách:
  code  chỉ đọc được các repo đã clone (ws/)
  file  đọc thẳng file của kho tri thức (packs/)
  mcp   hỏi system-map qua MCP
Đáp án lấy từ packs/. Cần chay_hub.py đang chạy.   python3 do_hieu_qua.py [số lần lặp, mặc định 2]
"""
import json
import os
import statistics
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor

from chay_hub import HERE, HUB, URL, load_tokens
from demo_sdlc import claude_env, mcp_config
from tao_demo import TEAMS

SV = "Trả về danh sách dạng team/tên-repo."


def uses(repo):
    """Các repo mà repo này gọi trực tiếp, đúng như tao_demo.py ghi vào catalog."""
    team, name = repo.split("/")
    raw = next(r[-1] for r in TEAMS[team][2] if r[0] == name)
    return {u if "/" in u else next(f"{t}/{u}" for t, v in TEAMS.items() if any(r[0] == u for r in v[2])) for u in raw}


def callers(*repos):
    return {f"{t}/{r[0]}" for t, v in TEAMS.items() for r in v[2] if uses(f"{t}/{r[0]}") & set(repos)}


ACH = callers("payments/ach-operations")
CASES = [
    ("Những service nào gọi trực tiếp API của deposits/position-keeping? " + SV,
     " ".join(callers("deposits/position-keeping"))),
    ("Những service nào gọi trực tiếp API của payments/swift-gateway? " + SV, " ".join(callers("payments/swift-gateway"))),
    ("Đổi API của payments/ach-operations thì những service nào bị ảnh hưởng, tính cả gián tiếp, tối đa 2 tầng? " + SV,
     " ".join(ACH | callers(*ACH))),
    ("Service cho vay mua nhà (mortgage) gọi trực tiếp những service nào? " + SV,
     " ".join(uses("lending/mortgage-loan"))),
    ("Những service nào gọi trực tiếp API hạn mức của team payments (payments/limit-service)? " + SV, " ".join(callers("payments/limit-service"))),
    ("Những service nào gọi trực tiếp dịch vụ chấm điểm gian lận? " + SV, " ".join(callers("risk/fraud-evaluation"))),
    ("Cấp phép giao dịch thẻ trả mã nào khi không đủ hạn mức và mã nào khi nghi gian lận? Trả về danh sách mã.", "51 59"),
    ("Tài khoản bị phong tỏa toàn bộ thì trả mã lỗi nào? Trả về danh sách mã.", "ACC-423"),
]
SCHEMA = json.dumps({"type": "object", "required": ["dap_an"], "properties": {
    "dap_an": {"type": "array", "items": {"type": "string"}, "description": "để rỗng nếu không tìm được căn cứ"}}})
SYSTEM = "Chỉ trả lời dựa trên dữ liệu đọc được bằng tool, không đoán. Không có căn cứ thì trả danh sách rỗng."


def run(job):
    arm, i, _ = job
    q, want = CASES[i]
    cmd = ["claude", "-p", "--output-format", "json", "--model", os.environ.get("CLAUDE_MODEL", "sonnet"), "--restricted",
           "--strict-mcp-config", "--no-session-persistence", "--append-system-prompt", SYSTEM, "--json-schema", SCHEMA]
    cwd = {"code": HERE / "ws", "file": HERE / "packs", "mcp": HUB / "trong"}[arm]
    if arm == "mcp":
        cmd += ["--mcp-config", str(HUB / "mcp.json"), "--allowedTools", "mcp__system-map", "--tools", ""]
    else:
        cmd += ["--tools", "Read,Glob,Grep"]
    p = subprocess.run(cmd, input=q, capture_output=True, text=True, cwd=cwd, env=claude_env(), timeout=300)
    e = json.loads(p.stdout)
    e = e[-1] if isinstance(e, list) else e
    if e.get("is_error"):
        raise SystemExit(f"Claude Code báo lỗi: {e.get('result')}")
    got = {x.strip().strip("`") for x in (e.get("structured_output") or {}).get("dap_an", [])}
    want = set(want.split())
    u = e["usage"]
    return {"cach": arm, "cau": i + 1, "dung_het": got == want, "dung": len(got & want), "thua": sorted(got - want), "thieu": sorted(want - got),
            "luot": e["num_turns"], "giay": e["duration_ms"] / 1000, "usd": e["total_cost_usd"],
            "token_vao": u["input_tokens"] + u["cache_read_input_tokens"] + u["cache_creation_input_tokens"], "token_ra": u["output_tokens"]}


def main():
    n = int(sys.argv[1]) if len(sys.argv) > 1 else 2
    (HUB / "trong").mkdir(exist_ok=True)
    mcp_config(HUB / "mcp.json", URL, load_tokens()["RISK_TOKEN"])
    jobs = [(a, i, k) for k in range(n) for i in range(len(CASES)) for a in ("code", "file", "mcp")]
    with ThreadPoolExecutor(6) as ex:
        rows = list(ex.map(run, jobs))
    (HERE / "do-hieu-qua.json").write_text(json.dumps(rows, ensure_ascii=False, indent=1), encoding="utf-8")
    total = sum(len(c[1].split()) for c in CASES) * n
    print("cách | câu đúng hoàn toàn | mục đúng | mục thừa | lượt (trung vị) | giây (trung vị) | token vào (trung vị) | USD tổng")
    for a in ("code", "file", "mcp"):
        r = [x for x in rows if x["cach"] == a]
        med = lambda k: statistics.median(x[k] for x in r)
        print(f"{a} | {sum(x['dung_het'] for x in r)}/{len(r)} | {sum(x['dung'] for x in r)}/{total} | {sum(len(x['thua']) for x in r)} | "
              f"{med('luot'):.0f} | {med('giay'):.1f} | {med('token_vao'):,.0f} | {sum(x['usd'] for x in r):.2f}")
    for x in rows:
        if not x["dung_het"] and x["cach"] != "code":
            print("sai:", x["cach"], "câu", x["cau"], "thừa", x["thua"], "thiếu", x["thieu"])


if __name__ == "__main__":
    main()
