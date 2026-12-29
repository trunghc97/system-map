#!/usr/bin/env python3
"""Sinh dữ liệu mẫu từ bộ BIAN giả: kho-kien-truc.json (kho kiến trúc giả) và kho-team/ (phần mỗi team giữ).

kho-kien-truc.json cố ý chỉ có thứ kho kiến trúc thường có: ứng dụng, domain, quan hệ GIỮA ỨNG DỤNG.
Không có địa chỉ Git, từ khóa, lệnh build hay API; những thứ đó nằm ở kho-team/<team>/repo.csv.
"""
import csv
import json
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
from tao_demo import DOCS, GIT, TEAMS  # noqa: E402
from bian_v9 import DOMAINS  # noqa: E402

# Ứng dụng gồm nhiều repo: (tên, mô tả, [repo, repo chính đứng đầu])
GROUPS = [
    ("Mobile Banking cá nhân", "Ứng dụng mobile và lớp API cho khách hàng cá nhân", ["channels/retail-bff", "channels/retail-mobile-app"]),
    ("Quản lý thẻ tín dụng", "Phát hành thẻ, hạn mức và sao kê thẻ tín dụng", ["cards/credit-card", "cards/limit-service", "cards/card-billing"]),
    ("Danh mục sản phẩm", "Sản phẩm, biểu phí, lãi suất và ưu đãi giá", ["product/product-directory", "product/interest-rate", "product/discount-pricing"]),
]
COLS = ["app_id", "repo", "remote", "nhanh", "loai", "build", "tu_khoa", "mo_ta", "cung_cap_api", "goi_api"]


def repos():
    return {f"{t}/{r[0]}": r for t, v in TEAMS.items() for r in v[2]}


def uses(rid):
    """Repo mà rid gọi tới, dạng team/repo."""
    every = repos()
    return [u if "/" in u else next(k for k in every if k.split("/")[1] == u) for u in every[rid][4]]


def main():
    every, app_of, apps = repos(), {}, []
    grouped = {r: g for g in GROUPS for r in g[2]}
    for rid, (name, sd, desc, _, _) in every.items():
        if rid in app_of:
            continue
        title, text, members = grouped.get(rid, (name.replace("-", " ").title(), desc, [rid]))
        aid = f"APP-{len(apps) + 1:04d}"
        app_of.update({m: aid for m in members})
        area, dom = DOMAINS[every[members[0]][1]]
        apps.append({"id": aid, "name": title, "description": text, "business_area": area, "business_domain": dom,
                     "service_domain": every[members[0]][1], "owner": "Đội " + TEAMS[rid.split("/")[0]][0],
                     "status": "ACTIVE", "updated_at": "2026-12-20"})
    for title, text, status in [("Core Banking (mua ngoài)", "Phần mềm lõi của nhà cung cấp, ngân hàng không giữ mã nguồn", "ACTIVE"),
                                ("Cổng thẻ thế hệ cũ", "Đã thay bằng ứng dụng khác, chờ gỡ bỏ", "RETIRED")]:
        apps.append({"id": f"APP-{len(apps) + 1:04d}", "name": title, "description": text, "business_area": "Operations",
                     "business_domain": "Operational Services", "service_domain": "", "owner": "Khối CNTT",
                     "status": status, "updated_at": "2026-12-20"})
    flows = sorted({(app_of[a], app_of[b]) for a in every for b in uses(a) if app_of[a] != app_of[b]})
    (HERE / "kho-kien-truc.json").write_text(json.dumps(
        {"applications": apps, "integrations": [{"source": a, "target": b} for a, b in flows]}, ensure_ascii=False, indent=1), encoding="utf-8")

    for team, (title, visibility, rows) in TEAMS.items():
        d = HERE / "kho-team" / team
        (d / "docs").mkdir(parents=True, exist_ok=True)
        (d / "team.yaml").write_text(f"team: {team}\ntitle: {json.dumps(title, ensure_ascii=False)}\nvisibility: {visibility}\n"
                                     f"source_url: https://{GIT}/{team}/knowledge/blob/main\n", encoding="utf-8")
        for name, text in DOCS.get(team, []):
            (d / "docs" / name).write_text(text, encoding="utf-8")
        order = [r for _, _, m in GROUPS for r in m]
        rows = sorted(rows, key=lambda r: order.index(f"{team}/{r[0]}") if f"{team}/{r[0]}" in order else 99)
        with open(d / "repo.csv", "w", newline="", encoding="utf-8-sig") as f:  # có BOM để Excel mở đúng tiếng Việt
            w = csv.writer(f)
            w.writerow(COLS)
            for name, _, desc, kw, _ in rows:
                rid, web = f"{team}/{name}", name in ("retail-mobile-app", "corporate-portal")
                calls = [f"{u.split('/')[1]}-api" if u.startswith(team + "/") else u + "-api" for u in uses(rid)]
                w.writerow([app_of[rid], name, f"https://{GIT}/{team}/{name}.git", "develop", "website" if web else "service",
                            "npm ci && npm test" if web else "mvn -q verify", kw, desc if rid in grouped else "",
                            "" if web else f"{name}-api", "; ".join(calls) or "-"])
    print(f"{len(apps)} ứng dụng, {len(flows)} quan hệ, {len(every)} repo, {len(TEAMS)} team")


if __name__ == "__main__":
    main()
