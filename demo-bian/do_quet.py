#!/usr/bin/env python3
"""Đo lệnh scan: sinh code giả cho 91 repo, mỗi quan hệ gọi theo một kiểu, xóa hết khai báo consumesApis rồi xem scan tìm lại được bao nhiêu.

Kiểu gọi do chính tác giả lệnh scan chọn, nên kết quả chỉ cho biết lệnh làm đúng những kiểu đã hỗ trợ.
Chạy trong thư mục tạm, không đụng packs/ và ws/.   python3 do_quet.py
"""
import json
import re
import shutil
import subprocess
import tempfile
from collections import Counter
from pathlib import Path

from gia_lap import BIN, HERE
from tao_demo import GIT, TEAMS, make_repo

NAMES = {f"{t}/{r[0]}": r for t, v in TEAMS.items() for r in v[2]}


def uses(rid):
    return [u if "/" in u else next(k for k in NAMES if k.split("/")[1] == u) for u in NAMES[rid][4]]


def call(style, i, to):
    """(tên file, nội dung) của một lời gọi tới to = team/repo."""
    team, name = to.split("/")
    env = name.upper().replace("-", "_")
    return {
        "feign": (f"src/main/java/C{i}.java", f'@FeignClient(name = "{name}", path = "/{name}")\ninterface C{i} {{}}\n'),
        "url trong yaml": (f"config/c{i}.yml", f"client:\n  url: ${{{env}_URL:http://{name}:8080}}\n"),
        "url k8s": (f"config/k{i}.properties", f"client.url=http://{name}.{team}.svc.cluster.local:8080\n"),
        "biến môi trường": (f"src/main/java/E{i}.java", f'class E{i} {{ String u = System.getenv("{env}_API_URL"); }}\n'),
        "bản sao đặc tả": (f"client/{name}.yaml", f"openapi: 3.0.3\ninfo: {{title: {name}-api, version: 1.0.0}}\npaths: {{}}\n"),
        "ghép lúc chạy": (f"src/main/java/D{i}.java", f'class D{i} {{ String u = registry.find(PREFIX + "{name[:3]}" + id); }}\n'),
        "kafka": (f"src/main/java/K{i}.java", f'class K{i} {{ void on() {{ consumer.subscribe("{name}.events.v1"); }} }}\n'),
    }[style]


STYLES = ["feign", "url trong yaml", "url k8s", "biến môi trường", "bản sao đặc tả"] * 2 + ["ghép lúc chạy", "kafka"]


def main():
    tmp = Path(tempfile.mkdtemp(prefix="quet-"))
    truth, style_of, n = set(), {}, 0
    for j, (rid, row) in enumerate(NAMES.items()):
        team, name = rid.split("/")
        files = {"README.md": f"# {name}\nTham khảo http://position-keeping:8080\n",
                 "src/test/java/ATest.java": '"http://swift-gateway:8080"\n',
                 "src/main/java/Old.java": '// http://letter-of-credit:8080\nclass Old { String ns = "http://www.w3.org/2001/XMLSchema"; }\n'}
        if name not in ("retail-mobile-app", "corporate-portal"):  # hai repo giao diện không cung cấp API
            files["openapi.yaml"] = f"openapi: 3.0.3\ninfo: {{title: {name}-api, version: 1.0.0}}\npaths: {{}}\n"
        for to in uses(rid):
            style = STYLES[n % len(STYLES)]
            path, text = call(style, n, to)
            files[path], n = text, n + 1
            truth.add((rid, to))
            style_of[rid, to] = style
        make_repo(tmp / "ws" / team / name, f"https://{GIT}/{team}/{name}.git", files)
    shutil.copytree(HERE / "packs", tmp / "packs")
    for f in (tmp / "packs").glob("*/catalog/*.yaml"):
        f.write_text(re.sub(r"consumesApis: .*", "consumesApis: []", f.read_text(encoding="utf-8")), encoding="utf-8")
    (tmp / "c.yaml").write_text(json.dumps({"packs": [str(tmp / "packs" / t) for t in TEAMS], "cache": str(tmp / "cache")}))

    sure, maybe, wrong = set(), set(), set()
    for team in TEAMS:
        out = subprocess.run([BIN, "scan", "-config", str(tmp / "c.yaml"), "-code", str(tmp / "ws"), str(tmp / "packs" / team)],
                             capture_output=True, text=True, check=True).stdout
        for line in out.splitlines():
            if re.fullmatch(r"[a-z-]+/[a-z0-9-]+", line):
                rid = line
            elif m := re.match(r"  \+ consumesApis: (\S+)-api ", line):
                e = (rid, m[1] if "/" in m[1] else f"{team}/{m[1]}")
                (sure if e in truth else wrong).add(e)
            elif m := re.match(r"  \? gọi \S+, có thể là (.*?)   \(", line):
                maybe |= {(rid, x) for x in m[1].split(" hoặc ")} & truth
            elif line.startswith("  +") or line.startswith("  ?"):
                wrong.add((rid, line.strip()))
    total, found, ask = Counter(style_of.values()), Counter(style_of[e] for e in sure), Counter(style_of[e] for e in maybe - sure)
    r = {"quan_he": len(truth), "tim_dung": len(sure), "can_nguoi_chon": len(maybe - sure), "bao_nham": len(wrong),
         "theo_kieu": {s: f"{found[s]}+{ask[s]}/{total[s]}" for s in total}}
    (HERE / "do-quet.json").write_text(json.dumps(r, ensure_ascii=False, indent=1), encoding="utf-8")
    print(json.dumps(r, ensure_ascii=False, indent=1))
    print("sót ở kiểu đã hỗ trợ:", [e for e in truth - sure - maybe if style_of[e] not in ("ghép lúc chạy", "kafka")][:9])
    print("báo nhầm:", sorted(wrong)[:9])


if __name__ == "__main__":
    main()
