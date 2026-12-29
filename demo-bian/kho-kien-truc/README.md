# Đồng bộ kho kiến trúc vào system-map (bản thử)

```text
Kho kiến trúc (MCP)  ứng dụng, domain, quan hệ ──┐
                                                 ├─ dong_bo.py ─ validate ─ push ─> hub system-map ─> AI agent
kho-team/<team>/ ─── repo.csv, docs/ ────────────┘
```

**Kho kiến trúc ở đây là giả.** Tên tool (`list_applications`, `list_integrations`) và tên trường là phỏng đoán. Khi có hệ thống thật, sửa hàm `read()` trong `nguon.py`; phần còn lại giữ nguyên.

## Ai giữ gì

| Thông tin | Nguồn |
| --- | --- |
| Mô tả, domain, đơn vị sở hữu, ứng dụng ngừng dùng | Kho kiến trúc |
| Địa chỉ Git, từ khóa, lệnh build | `repo.csv` của team |
| Repo gọi API nào | `repo.csv`; để trống thì tạm dùng quan hệ mức ứng dụng của kho kiến trúc |
| Quy tắc nghiệp vụ, mã lỗi | `docs/` của team |

Các cột cần chú ý trong `repo.csv`:

- `app_id`: mã ứng dụng ở kho kiến trúc. Một ứng dụng nhiều repo thì ghi nhiều dòng, repo chính đứng đầu.
- `mo_ta`: cần điền khi ứng dụng có nhiều repo, để agent phân biệt được chúng.
- `goi_api`: có thể lấy từ lệnh `system-map scan`, chạy trên `.dong-bo/packs/<team>`. Cách nhau bằng `;`. API của team khác ghi `team/ten-api`. Ghi `-` nếu chắc chắn không gọi ai; để trống nghĩa là chưa khai.

## Chạy

Thử toàn bộ, tự dựng hub và MCP giả riêng trong thư mục tạm:

```bash
python3 chay_thu.py
```

Dùng thật thì đặt `KHO_KIEN_TRUC_URL`, `KHO_KIEN_TRUC_TOKEN`, `SYSTEM_MAP_URL`, `SYSTEM_MAP_TOKEN`, rồi xem trước khi đẩy:

```bash
python3 dong_bo.py
```

```bash
python3 dong_bo.py --day
```

Đặt lịch bằng cron hoặc công cụ có sẵn. Mã thoát 1 là có team bị giữ lại, 2 là không đọc được kho kiến trúc.

## Khi có sự cố

- Nguồn ngừng, sai token, trả rỗng hoặc thiếu dòng: không đẩy gì, hub giữ bản gần nhất.
- Ứng dụng biến mất mà không báo ngừng dùng, hoặc team điền thiếu: chỉ team đó bị giữ lại.
- Hai nguồn ghi khác nhau về quan hệ: vẫn đẩy, và in ra dòng `lệch` để người xem.
- Hub bị mất dữ liệu: xóa `.dong-bo/da-day.json` rồi chạy lại để đẩy hết.

Khi đã dùng job này thì team không tự `push` nữa, vì mỗi lần đẩy thay toàn bộ kho của team.
