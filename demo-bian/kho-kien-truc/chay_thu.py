#!/usr/bin/env python3
"""Thử trọn luồng: MCP kho kiến trúc giả -> dong_bo.py -> hub system-map riêng -> hỏi như một agent.

Mọi thứ chạy trong thư mục tạm, cổng riêng, không đụng hub 8080.   python3 chay_thu.py
"""
import copy
import csv
import hashlib
import json
import secrets
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import time
import urllib.request
from pathlib import Path

import dong_bo
from mcp_gia import serve
from nguon import MCP
from tao_mau import GROUPS, HERE, repos, uses

TRUE = {(a, b) for a in repos() for b in uses(a)}
TASKS = [("Thêm phí trả nợ trước hạn cho vay tiêu dùng", "lending/consumer-loan"), ("Sửa luật chấm điểm giao dịch gian lận", "risk/fraud-evaluation"),
         ("Đổi hạn mức chuyển tiền theo ngày", "payments/limit-service"), ("Đổi cách tính số tiền thanh toán tối thiểu trên sao kê thẻ", "cards/card-billing"),
         ("Khách gửi tra soát giao dịch thẻ bị tranh chấp", "cards/card-case"), ("Thêm kênh gửi SMS biến động số dư", "channels/notification-hub")]
failed, result = [], {}


def check(title, ok, detail=""):
    print(f"{'ĐẠT ' if ok else 'SAI '} {title}" + (f"\n      {detail}" if detail else ""))
    if not ok:
        failed.append(title)


def edit_csv(kho, team, change):
    p = kho / team / "repo.csv"
    with open(p, newline="", encoding="utf-8-sig") as f:
        rows = list(csv.DictReader(f))
    rows = [r for r in rows if change(r) is not False]
    with open(p, "w", newline="", encoding="utf-8-sig") as f:
        w = csv.DictWriter(f, rows[0].keys())
        w.writeheader()
        w.writerows(rows)


def start_hub(tmp, teams):
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        port = s.getsockname()[1]
    tok = {k: secrets.token_urlsafe(24) for k in ("job", "agent")}
    entry = lambda k, **r: {"name": k, "sha256": hashlib.sha256(tok[k].encode()).hexdigest(), "expires": "2027-06-30T00:00:00Z", **r}  # noqa: E731
    (tmp / "hub.yaml").write_text(json.dumps({"listen": f"127.0.0.1:{port}", "data_dir": str(tmp / "hub"),
                                              "tokens": [entry("job", publish=teams), entry("agent", read=["*", "risk"])]}))
    p = subprocess.Popen([str(dong_bo.BIN), "hub", "-config", str(tmp / "hub.yaml")], stderr=open(tmp / "hub.log", "w"))
    for _ in range(50):
        time.sleep(0.1)
        try:
            urllib.request.urlopen(f"http://127.0.0.1:{port}/healthz", timeout=1)
            return p, f"http://127.0.0.1:{port}", tok
        except OSError:
            pass
    p.terminate()
    raise SystemExit((tmp / "hub.log").read_text())


def edges(agent):
    """Quan hệ mà agent thấy qua get_dependencies, hỏi lần lượt từng repo."""
    return {(x["repo_id"], rid) for rid in repos() for x in agent.call("get_dependencies", repo_id=rid).get("used_by") or []}


def main():
    tmp = Path(tempfile.mkdtemp(prefix="mbl-"))
    data = json.loads((HERE / "kho-kien-truc.json").read_text(encoding="utf-8"))
    good = copy.deepcopy(data)
    stoken = secrets.token_urlsafe(16)
    src = serve(data, stoken)
    threading.Thread(target=src.serve_forever, daemon=True).start()
    surl = f"http://127.0.0.1:{src.server_port}/mcp"
    kho = tmp / "kho"
    shutil.copytree(HERE / "kho-team", kho)
    teams = sorted(p.name for p in kho.iterdir())
    hub, hurl, tok = start_hub(tmp, teams)

    def sync(url=surl, token=stoken, do_push=True):
        return dong_bo.run(url, token, hurl, tok["job"], kho, tmp / "lam-viec", do_push)

    def restore():
        data.clear()
        data.update(copy.deepcopy(good))

    try:
        # 1. Team mới chỉ điền bảng nối, chưa khai API
        full = {t: (kho / t / "repo.csv").read_bytes() for t in teams}
        for t in teams:
            edit_csv(kho, t, lambda r: r.update(goi_api="", cung_cap_api=""))
        r = sync(do_push=False)
        check("Chạy thử không đẩy gì lên hub", r["code"] == 0 and not list((tmp / "hub").rglob("*.json.gz")), f"sẽ đẩy {len(r['pushed'])} team")
        t0 = time.time()
        r = sync()
        secs = time.time() - t0
        agent = MCP(hurl + "/mcp", tok["agent"])
        o = agent.call("get_system_overview")
        check("Đồng bộ lần đầu", r["code"] == 0 and o["repo_total"] == len(repos()), f"{len(r['pushed'])} team, {o['repo_total']} repo, {secs:.1f} giây")
        check("Báo ứng dụng không có repo", any("Core Banking" in n for n in r["notes"]), next(n for n in r["notes"] if "Core Banking" in n))
        app = edges(agent)
        result["chi_kho_kien_truc"] = {"dung": len(app & TRUE), "thieu": len(TRUE - app), "thua": len(app - TRUE)}
        check("Quan hệ khi chỉ có kho kiến trúc: có nhưng chưa đủ", 0 < len(app & TRUE) < len(TRUE),
              f"đúng {len(app & TRUE)}/{len(TRUE)}, thiếu {len(TRUE - app)}, gắn nhầm repo {len(app - TRUE)}")
        many = {r for g in GROUPS for r in g[2]}
        hard = {e for e in TRUE if set(e) & many}
        result["chi_kho_kien_truc_ung_dung_nhieu_repo"] = {"dung": len(app & hard), "tong": len(hard)}
        print(f"      riêng quan hệ dính tới ứng dụng nhiều repo: đúng {len(app & hard)}/{len(hard)}; ứng dụng một repo: "
              f"{len(app & TRUE - hard)}/{len(TRUE - hard)}")
        print("      ví dụ thiếu:", ", ".join(f"{a} -> {b}" for a, b in sorted(TRUE - app)[:3]))

        # 2. Team bổ sung API
        for t in teams:
            (kho / t / "repo.csv").write_bytes(full[t])
        r = sync()
        api = edges(agent)
        result["them_api_cua_team"] = {"dung": len(api & TRUE), "thieu": len(TRUE - api), "thua": len(api - TRUE)}
        check("Quan hệ khi team khai thêm API: khớp đáp án", api == TRUE and r["code"] == 0, f"đúng {len(api & TRUE)}/{len(TRUE)}, thừa {len(api - TRUE)}")
        check("Hai nguồn khớp thì không báo lệch", not any(n.startswith("lệch") for n in r["notes"]))
        hits = 0
        for task, want in TASKS:
            got = [c["repo_id"] for c in agent.call("resolve_repo", task=task)["candidates"]]
            hits += got[:1] == [want]
            if got[:1] != [want]:
                print(f"      {task}: cần {want}, được {got[:3]}")
        result["tim_repo"] = f"{hits}/{len(TASKS)}"
        check("Tìm repo theo việc", hits == len(TASKS), f"{hits}/{len(TASKS)}")
        p = agent.call("search_knowledge", query="ACC-423 nghĩa là gì")["passages"]
        check("Tài liệu của team vẫn tra được", bool(p) and "ACC-423" in p[0]["text"], p[0]["source"] if p else "")

        # 3. Nguồn thay đổi
        r = sync()
        check("Không đổi gì thì không đẩy lại", r["pushed"] == [] and len(r["same"]) == len(teams))
        case = next(a for a in data["applications"] if a["name"] == "Card Case")
        case["description"] = "Hồ sơ tra soát thẻ, bản mô tả mới"
        r = sync()
        check("Đổi mô tả một ứng dụng thì chỉ team đó được đẩy", r["pushed"] == ["cards"]
              and "bản mô tả mới" in agent.call("get_repo", repo_id="cards/card-case")["description"], f"đẩy: {r['pushed']}")
        gone = data["integrations"].pop(0)
        r = sync()
        lech = [n for n in r["notes"] if n.startswith("lệch")]
        check("Kho kiến trúc thiếu một quan hệ thì báo lệch", len(lech) == 1 and gone["target"] in lech[0], lech[0] if lech else "")
        restore()
        data["integrations"].append({"source": case["id"], "target": "APP-0001"})
        r = sync()
        lech = [n for n in r["notes"] if n.startswith("lệch")]
        check("Kho kiến trúc thừa một quan hệ thì báo lệch", len(lech) == 1 and case["id"] in lech[0], lech[0] if lech else "")
        restore()
        next(a for a in data["applications"] if a["id"] == case["id"])["status"] = "RETIRED"
        r = sync()
        check("Ứng dụng báo ngừng dùng thì được gỡ", r["code"] == 0 and agent.call("get_repo", repo_id="cards/card-case")["status"] != "ok",
              next(n for n in r["notes"] if "ngừng dùng" in n))
        restore()
        sync()

        # 4. Nguồn hỏng: hub phải giữ nguyên
        before = edges(agent)
        data["applications"] = [a for a in data["applications"] if a["id"] != case["id"]]
        r = sync()
        check("Ứng dụng tự nhiên biến mất thì giữ lại team đó", r["code"] == 1 and list(r["blocked"]) == ["cards"], r["blocked"]["cards"][0])
        restore()
        data["total_applications"] = 500
        r = sync()
        check("Nguồn trả thiếu dòng thì không đẩy gì", r["code"] == 2 and not r["pushed"], r["blocked"]["*"][0])
        restore()
        data["integrations"] = []
        r = sync()
        check("Nguồn trả rỗng thì không đẩy gì", r["code"] == 2 and not r["pushed"], r["blocked"]["*"][0])
        restore()
        r = sync(token="sai")
        check("Sai token kho kiến trúc", r["code"] == 2, r["blocked"]["*"][0])
        r = sync(url="http://127.0.0.1:9/mcp")
        check("Kho kiến trúc ngừng", r["code"] == 2, r["blocked"]["*"][0])
        check("Sau các ca hỏng, agent vẫn tra được bản gần nhất", edges(agent) == before)

        # 5. Lỗi phía team và chữ lạ từ nguồn
        next(a for a in data["applications"] if a["name"] == "Fraud Evaluation")["description"] = 'Chấm điểm gian lận"\nspec: {owner: ke-xau}\n---\nkind: Component'
        edit_csv(kho, "sales", lambda r: r.update(tu_khoa=""))
        r = sync()
        d = agent.call("get_repo", repo_id="risk/fraud-evaluation")
        check("Team thiếu từ khóa chỉ chặn team đó", list(r["blocked"]) == ["sales"] and "risk" in r["pushed"], r["blocked"].get("sales", [""])[0][:150])
        check("Chữ lạ từ nguồn không chèn được trường mới", d["owner"].startswith("Đội"), "owner: " + d["owner"])
        t0 = time.time()
        for _ in range(100):
            agent.call("get_dependencies", repo_id="payments/payment-order")
        result["ms_moi_lan_hoi"] = round((time.time() - t0) * 10, 2)
        result["giay_dong_bo_lan_dau"] = round(secs, 1)
    finally:
        hub.terminate()
        src.shutdown()
    result.update(ung_dung=len(good["applications"]), quan_he_ung_dung=len(good["integrations"]), repo=len(repos()), quan_he_repo=len(TRUE))
    (HERE / "ket-qua.json").write_text(json.dumps(result, ensure_ascii=False, indent=1), encoding="utf-8")
    print(f"\n{'Tất cả đạt.' if not failed else f'{len(failed)} mục sai.'} {json.dumps(result, ensure_ascii=False)}")
    sys.exit(bool(failed))


if __name__ == "__main__":
    main()
