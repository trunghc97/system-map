# Sự cố
Khách gọi lên: đã gửi tra soát một giao dịch thẻ trên app và thấy hồ sơ đang xử lý, nhưng số tiền tối thiểu phải trả vẫn gồm cả khoản đó. Kiểm tra ở service nào, theo luồng gọi nào?

# Trả lời
**Service cần kiểm tra:** `cards/card-billing` (cards-team), nơi tính số tiền tối thiểu, và chỗ nó lấy danh sách khoản đang tra soát từ `cards/card-case`.

**Luồng theo tài liệu:**
1. `retail-mobile-app` → `retail-bff` (`POST`/`GET /cards/{cardId}/disputes`). BFF kiểm tra thẻ thuộc khách rồi proxy sang `card-case-api`.
2. `card-case` giữ hồ sơ. Khi tạo hồ sơ nó gọi `credit-card-api` và `card-clearing-api`. Khi đổi trạng thái nó gọi `notification-hub-api`.
3. `card-billing` gọi `GET /card-cases/open-transactions` của `card-case` để lấy các khoản đang tra soát, rồi trừ chúng khỏi dư nợ sao kê trước khi tính số tiền tối thiểu.

**Nguyên nhân khả dĩ (theo mục "Chưa chốt" của tài liệu, chưa kiểm chứng trên code hay log thật):**
- **`card-billing` chưa nối vào luồng tính (nghi vấn số một):** `card-billing` mới có `DisputedTransactionClient` ở dạng interface. Chưa thấy bản cài đặt gọi HTTP và chưa thấy chỗ nối vào luồng tính sao kê.
- **Lỗi gọi `card-case` chưa được xử lý:** nếu lời gọi lỗi, khoản đó có thể không bị loại.
- **Trạng thái hồ sơ:** `card-case` chỉ loại hồ sơ đang mở. Khoản `CHAP_THUAN` hiện được tính lại vào số tiền tối thiểu, dù thiết kế nói vẫn loại. Khách thấy "đang xử lý" nên ít khả năng là trường hợp này. `card-case` cũng chưa có endpoint đổi trạng thái, nên chưa rõ nguồn nào chuyển `DANG_XU_LY`, `CHAP_THUAN`, `TU_CHOI`.
- **Sao kê đã lập:** sao kê đã lập được giữ nguyên (giả định 6, cần xác nhận). Nếu sao kê chốt trước khi khách gửi hồ sơ, số tối thiểu trên sao kê đó vẫn gồm khoản này.
- **Lưu trữ:** repository của `card-case` là in-memory, nên hồ sơ mất khi service khởi động lại và khoản đó không còn nằm trong danh sách đang mở.

**Việc nên làm:**
1. Gọi `GET /card-cases/open-transactions` và xem hồ sơ của khách có trong kết quả không, để biết lỗi nằm ở `card-case` hay `card-billing`.
2. Kiểm tra log hoặc cấu hình `card-billing` xem `DisputedTransactionClient` đã có bản cài đặt và được gọi khi tính sao kê chưa.
3. Đối chiếu ngày lập sao kê với ngày khách gửi hồ sơ.

Nguồn: docs/tra-soat-the-mobile.md (mục Luồng, Chưa chốt), docs/sao-ke-the.md, docs/tra-soat-the.md, catalog/card-case
