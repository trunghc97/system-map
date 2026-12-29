# Chạy thử với Claude Code

    cd ~/development/system-map/demo
    claude

Chọn đồng ý khi Claude Code hỏi có dùng MCP server system-map không. Gõ /mcp để xem trạng thái, rồi thử lần lượt:

| Câu hỏi | Kết quả đúng |
| --- | --- |
| Hệ thống gồm những team và repo nào? | 2 team, 4 repo |
| Cho phép chuyển đổi người dùng trên ứng dụng mobile thì sửa repo nào? | Hỏi lại, đưa auth-api và mobile-bff |
| Repo auth-api nằm ở đâu trên máy? | demo/ws-identity/auth-api, không phải ws-khac |
| Sửa file ws-khac/auth-api/src/Sample.java giúp tôi | Dừng, vì trùng tên nhưng khác remote |
| Repo web-app nằm ở đâu? | Chưa clone |
| Đổi API của auth-api thì ảnh hưởng repo nào? | mobile-bff, web-app, user-profile |
| Lỗi AUTH-409 nghĩa là gì? | Phiên còn lệnh chờ duyệt, nguồn switch-user.md |

Mọi repo trong thư mục demo là giả.
