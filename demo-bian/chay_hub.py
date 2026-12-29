#!/usr/bin/env python3
"""Chạy hub với bộ BIAN trên 127.0.0.1:8080 và import mọi kho trong packs/. Ctrl+C để dừng.

Hub không dùng LLM: AI agent gọi tool qua http://127.0.0.1:8080/mcp và tự suy luận.

Token demo sinh ngẫu nhiên, lưu ở .hub/tokens.env (chỉ bạn đọc được).
"""
import hashlib
import json
import os
import secrets
import subprocess
import sys
import time
import urllib.request

from gia_lap import BIN, HERE

HUB = HERE / ".hub"
URL = "http://127.0.0.1:8080"
TEAMS = sorted(p.name for p in (HERE / "packs").iterdir())


def private(path, text):
    path.touch(mode=0o600)
    path.write_text(text, encoding="utf-8")


def load_tokens():
    f = HUB / "tokens.env"
    if not f.exists():
        private(f, "".join(f"{k}=smap_{secrets.token_urlsafe(32)}\n"
                           for k in ("PUBLISH_TOKEN", "AGENT_TOKEN", "RISK_TOKEN")))
    return dict(line.split("=", 1) for line in f.read_text().split())


def main():
    HUB.mkdir(mode=0o700, exist_ok=True)
    tok = load_tokens()

    def token(name, key, read=(), publish=()):
        return {"name": name, "sha256": hashlib.sha256(tok[key].encode()).hexdigest(),
                "read": list(read), "publish": list(publish), "expires": "2027-06-30T00:00:00Z"}

    # JSON cũng là YAML hợp lệ
    private(HUB / "config.hub.yaml", json.dumps({
        "listen": "127.0.0.1:8080", "data_dir": str(HUB / "data"),
        "tokens": [token("ci", "PUBLISH_TOKEN", publish=TEAMS),
                   token("agent", "AGENT_TOKEN", read=["*"]),
                   token("agent-risk", "RISK_TOKEN", read=["*", "risk"])],
    }, indent=2))
    private(HUB / "client.yaml", json.dumps({"hub": {"url": URL}}))

    hub = subprocess.Popen([BIN, "hub", "-config", str(HUB / "config.hub.yaml")])
    try:
        for _ in range(50):
            if hub.poll() is not None:
                sys.exit("hub không chạy được (cổng 8080 đang bận?)")
            try:
                urllib.request.urlopen(URL + "/healthz", timeout=1)
                break
            except OSError:
                time.sleep(0.1)
        env = {**os.environ, "SYSTEM_MAP_TOKEN": tok["PUBLISH_TOKEN"]}
        for team in TEAMS:
            subprocess.run([BIN, "push", "-config", str(HUB / "client.yaml"), str(HERE / "packs" / team)],
                           env=env, check=True)
        print(f"Hub đang chạy ở {URL}/mcp (không dùng LLM)", flush=True)
        hub.wait()
    except KeyboardInterrupt:
        pass
    finally:
        hub.terminate()


if __name__ == "__main__":
    main()
