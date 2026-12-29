# Tổng thể

`system-map` chỉ là MCP: nhận kho tri thức và trả lời agent. Việc lấy dữ liệu từ code nằm ngoài project này.

```mermaid
flowchart TD
  C[Mã nguồn các repo] --> U
  D[Tài liệu, mô tả nghiệp vụ] --> U
  U["Nguồn cập nhật (ngoài project)<br/>người viết hoặc công cụ riêng"] -->|push kho của team| H
  subgraph M["system-map (project này)"]
    H[Nhận và kiểm tra kho] --> K[Kho theo team, phân quyền đọc]
    K --> T[MCP tools]
  end
  T --> A[AI agent trong AI-DLC]
```

## Ranh giới
| Phần | Trách nhiệm | Thuộc project |
| --- | --- | --- |
| Nguồn cập nhật | Tạo và giữ kho đúng với code, gọi `push` | Không |
| system-map | Kiểm tra, lưu, phân quyền, trả lời qua MCP | Có |

Hợp đồng giữa nguồn cập nhật và system-map: thư mục `team.yaml`, `catalog/*.yaml`, `docs/**/*.md`, gửi bằng `system-map push`.
Mỗi lần push thay toàn bộ kho của team; kho không hợp lệ bị từ chối và bản cũ giữ nguyên.
system-map không tự biết code đã đổi. Dữ liệu mới đến đâu phụ thuộc lần push gần nhất, xem `published_at` trong `get_repo`.

## Agent dùng trong AI-DLC
| Giai đoạn | Câu hỏi | Tool |
| --- | --- | --- |
| Inception | Yêu cầu này thuộc service nào, ảnh hưởng ai | `resolve_repo`, `get_dependencies` |
| Construction | API, lệnh build, quy tắc nghiệp vụ | `get_repo`, `search_knowledge` |
| Operations | Mã lỗi này của service nào | `search_knowledge` |
