#!/usr/bin/env python3
"""Gộp kho kiến trúc với phần mỗi team giữ (repo.csv + docs/), kiểm tra rồi đẩy lên hub system-map.

  python3 dong_bo.py            chỉ dựng, kiểm tra và in báo cáo, KHÔNG đẩy
  python3 dong_bo.py --day      đẩy các team đạt kiểm tra và có thay đổi

Biến môi trường: KHO_KIEN_TRUC_URL, KHO_KIEN_TRUC_TOKEN, SYSTEM_MAP_URL, SYSTEM_MAP_TOKEN (quyền publish).
Nguồn lỗi hoặc thiếu dữ liệu thì không đẩy gì, hub giữ bản gần nhất. Team nào sai thì chỉ team đó bị giữ lại.
Mã thoát: 0 ổn, 1 có team bị giữ lại, 2 không đọc được nguồn.
"""
import csv
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import unicodedata
from pathlib import Path

import nguon

HERE = Path(__file__).resolve().parent
BIN = HERE.parent.parent / "bin" / "system-map"
ANN = "system-map.local/"


def slug(s):
    s = unicodedata.normalize("NFKD", s.replace("đ", "d").replace("Đ", "D"))
    return "-".join(re.findall(r"[a-z0-9]+", s.encode("ascii", "ignore").decode().lower()))


def many(s):
    """'a; b' -> [a, b]; '-' -> [] (team xác nhận là không có); trống -> None (chưa khai)."""
    s = s.strip()
    return None if not s else [] if s == "-" else [x.strip() for x in s.split(";") if x.strip()]


def load_rows(team_dirs):
    """{team: [dòng repo.csv]}. Trong mỗi ứng dụng, repo đứng đầu là repo chính."""
    out = {}
    for d in team_dirs:
        with open(d / "repo.csv", newline="", encoding="utf-8-sig") as f:
            out[d.name] = [{k: (v or "").strip() for k, v in r.items() if k} for r in csv.DictReader(f)]
    return out


def build(apps, flows, rows):
    """Trả ({team: [entity]}, {team: [lỗi chặn]}, [ghi chú])."""
    packs, block, notes = {}, {t: [] for t in rows}, []
    repos_of = {}  # mã ứng dụng -> [team/repo]
    for t, rs in rows.items():
        for r in rs:
            repos_of.setdefault(r["app_id"], []).append(f"{t}/{r['repo']}")
    provider = {f"{t}/{a}": f"{t}/{r['repo']}" for t, rs in rows.items() for r in rs for a in many(r["cung_cap_api"]) or []}
    app_of = {rid: a for a, rids in repos_of.items() for rid in rids}

    for aid, a in apps.items():
        if aid not in repos_of and not a["retired"]:
            notes.append(f"{aid} {a['name']}: chưa team nào nối với repo, agent sẽ không thấy ứng dụng này")
    called = {}  # quan hệ mức ứng dụng suy từ API mà team khai
    declared = set()
    for team, rs in rows.items():
        ents, systems = [], {}
        for r in rs:
            aid, rid = r["app_id"], f"{team}/{r['repo']}"
            a = apps.get(aid)
            if not a:
                block[team].append(f"{rid}: kho kiến trúc không còn {aid} mà cũng không báo ngừng dùng")
                continue
            if a["retired"]:
                notes.append(f"{rid}: {aid} đã ngừng dùng, bỏ khỏi system-map")
                continue
            if len(repos_of[aid]) > 1 and not r["mo_ta"]:
                notes.append(f"{rid}: {aid} có {len(repos_of[aid])} repo nhưng repo này chưa có mo_ta riêng, agent dễ chọn nhầm")
            calls, depends = many(r["goi_api"]), []
            if calls is None:  # chưa khai API: dùng tạm quan hệ mức ứng dụng, chỉ gắn cho repo chính
                if repos_of[aid][0] == rid:
                    depends = [repos_of[b][0] for x, b in sorted(flows) if x == aid and b in repos_of and not apps.get(b, a)["retired"]]
            else:
                declared.add(rid)
                for c in calls:
                    p = provider.get(c if "/" in c else f"{team}/{c}")
                    if p and app_of[p] != aid:
                        called.setdefault((aid, app_of[p]), rid)
            sysname = slug(a["domain"])
            systems[sysname] = a
            desc = r["mo_ta"] or a["desc"]
            ents.append({"apiVersion": "backstage.io/v1alpha1", "kind": "Component", "metadata": {
                "name": r["repo"], "description": f"{desc} (BIAN: {a['sd']})" if a["sd"] else desc,
                "annotations": {ANN + "remote": r["remote"], ANN + "default-branch": r["nhanh"], ANN + "keywords": r["tu_khoa"],
                                ANN + "build": r["build"], ANN + "verified-at": a["updated"], ANN + "app-id": aid}},
                "spec": {"type": r["loai"] or "service", "lifecycle": "production", "owner": a["owner"], "system": sysname,
                         "providesApis": many(r["cung_cap_api"]) or [], "consumesApis": calls or [], "dependsOn": depends}})
        for name, a in sorted(systems.items()):
            ents.append({"apiVersion": "backstage.io/v1alpha1", "kind": "System",
                         "metadata": {"name": name, "description": a["domain"]}, "spec": {"owner": team, "domain": slug(a["area"])}})
        packs[team] = ents

    live = lambda x: x in repos_of and x in apps and not apps[x]["retired"]  # noqa: E731
    name = lambda x: f"{x} {apps[x]['name']}"  # noqa: E731
    for (x, y), rid in sorted(called.items()):
        if (x, y) not in flows and live(x) and live(y):
            notes.append(f"lệch: {rid} khai gọi {name(y)}, kho kiến trúc chưa ghi quan hệ này")
    for x, y in sorted(flows - set(called)):
        if live(x) and live(y) and all(r in declared for r in repos_of[x]):
            notes.append(f"lệch: kho kiến trúc ghi {name(x)} gọi {name(y)}, nhưng không repo nào khai gọi")
    return packs, block, notes


def write_pack(out, src, ents):
    shutil.rmtree(out, ignore_errors=True)  # out luôn là thư mục do job này sinh ra
    (out / "catalog").mkdir(parents=True)
    # JSON là YAML hợp lệ, nên chữ lấy từ kho kiến trúc không thể chèn thêm trường
    for i, e in enumerate(ents):
        (out / "catalog" / f"{i:03d}-{slug(e['metadata']['name'])}.yaml").write_text(json.dumps(e, ensure_ascii=False, indent=1), encoding="utf-8")
    shutil.copy(src / "team.yaml", out / "team.yaml")
    for f in sorted((src / "docs").rglob("*.md")):
        if f.is_file() and not f.is_symlink():
            to = out / f.relative_to(src)
            to.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(f, to)


def digest(d):
    h = hashlib.sha256()
    for f in sorted(p for p in d.rglob("*") if p.is_file()):
        h.update(str(f.relative_to(d)).encode() + b"\0" + f.read_bytes() + b"\0")
    return h.hexdigest()


def run(source_url, source_token, hub_url, hub_token, teams_dir=HERE / "kho-team", work=HERE / ".dong-bo", do_push=False):
    """Trả {"code", "pushed", "same", "blocked", "notes"}."""
    try:
        apps, flows = nguon.read(source_url, source_token)
    except (OSError, ValueError, KeyError, TypeError, StopIteration) as e:
        return {"code": 2, "pushed": [], "same": [], "blocked": {"*": [f"không đọc được kho kiến trúc: {e!r}"]}, "notes": []}
    dirs = sorted(d for d in Path(teams_dir).iterdir() if (d / "repo.csv").is_file())
    packs, block, notes = build(apps, flows, load_rows(dirs))
    work.mkdir(parents=True, exist_ok=True)
    state_file = work / "da-day.json"
    state = json.loads(state_file.read_text()) if state_file.exists() else {}
    if state.get("hub") != hub_url:
        state = {"hub": hub_url, "teams": {}}
    (work / "push.yaml").write_text(json.dumps({"hub": {"url": hub_url}}))
    env = {**os.environ, "SYSTEM_MAP_TOKEN": hub_token}
    pushed, same = [], []
    for d in dirs:
        t, out = d.name, work / "packs" / d.name
        if block[t]:
            continue
        write_pack(out, d, packs[t])
        cmd = lambda *a: subprocess.run([str(BIN), *a, str(out)], env=env, capture_output=True, text=True)  # noqa: E731
        r = cmd("validate")
        if r.returncode:
            block[t].append(r.stderr.strip() or r.stdout.strip())
            continue
        h = digest(out)
        if state["teams"].get(t) == h:
            same.append(t)
        elif do_push:
            r = cmd("push", "-config", str(work / "push.yaml"))
            if r.returncode:
                block[t].append("đẩy lỗi: " + r.stderr.strip())
                continue
            state["teams"][t] = h
            state_file.write_text(json.dumps(state))
            pushed.append(t)
        else:
            pushed.append(t)
    blocked = {t: e for t, e in block.items() if e}
    return {"code": 1 if blocked else 0, "pushed": pushed, "same": same, "blocked": blocked, "notes": notes}


def main():
    do_push = "--day" in sys.argv[1:]
    need = ["KHO_KIEN_TRUC_URL", "KHO_KIEN_TRUC_TOKEN"] + (["SYSTEM_MAP_URL", "SYSTEM_MAP_TOKEN"] if do_push else [])
    if miss := [k for k in need if not os.environ.get(k)]:
        sys.exit("thiếu biến môi trường: " + ", ".join(miss))
    e = os.environ
    r = run(e["KHO_KIEN_TRUC_URL"], e["KHO_KIEN_TRUC_TOKEN"], e.get("SYSTEM_MAP_URL", ""), e.get("SYSTEM_MAP_TOKEN", ""), do_push=do_push)
    print(("Đã đẩy: " if do_push else "Sẽ đẩy: ") + (", ".join(r["pushed"]) or "không có"))
    print("Không đổi: " + (", ".join(r["same"]) or "không có"))
    for t, errs in r["blocked"].items():
        print(f"GIỮ LẠI {t}:\n  " + "\n  ".join(errs))
    if r["notes"]:
        print("Cần xem:\n  " + "\n  ".join(r["notes"]))
    sys.exit(r["code"])


if __name__ == "__main__":
    main()
