#!/usr/bin/env python3
"""Claude Code trả lời vài câu kiểu lúc phát triển tính năng, chỉ bằng dữ liệu lấy từ system-map qua MCP.

    python3 hoi_thu.py ["câu hỏi khác"]     cần chay_hub.py đang chạy và đã claude auth login
"""
import sys

from chay_hub import HUB, URL, load_tokens
from demo_sdlc import claude, mcp_config

QUESTIONS = sys.argv[1:] or [
    "Làm tính năng chuyển tiền bằng quét mã VietQR trên app mobile cá nhân thì phải sửa những microservice nào?",
    "Thêm bước xác thực khuôn mặt khi chuyển tiền trên 10 triệu thì sửa ở đâu?",
    "Đổi API của position-keeping thì những service nào bị ảnh hưởng?",
]
config = mcp_config(HUB / "mcp.json", URL, load_tokens()["RISK_TOKEN"])
empty = HUB / "trong"
empty.mkdir(exist_ok=True)
for q in QUESTIONS:
    print(f"\n== {q}")
    print(claude("claude", "Chỉ trả lời dựa trên tool MCP system-map, không đoán. Trả lời ngắn bằng tiếng Việt, ghi nguồn.", q, config, cwd=empty)[0])
