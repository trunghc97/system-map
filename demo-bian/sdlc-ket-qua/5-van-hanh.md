# Sự cố
Khách gọi lên: thẻ tín dụng quẹt bị từ chối, máy POS hiện mã CARD-423. Nguyên nhân có thể là gì, xử lý ở service nào?

# Trả lời
**Ý nghĩa mã:** `CARD-423` nghĩa là thẻ đang bị khóa (`lockStatus != NONE`). Đây không phải lỗi hạn mức hay nghi ngờ gian lận. Khi thẻ bị khóa, hệ thống từ chối ngay, trước bước kiểm tra hạn mức và fraud. Quy tắc này áp dụng cho POS, ONLINE và ATM.

**Nguyên nhân có thể:**
1. `CUSTOMER_LOCKED`: khách tự khóa tạm thời trên app mobile. Đây là nguyên nhân hay gặp nhất. Khách có thể quên đã khóa, hoặc người thân đã bấm khóa.
2. `BANK_LOCKED`: ngân hàng khóa thẻ. Khách không tự mở được. Nếu khách thử mở trên app thì sẽ gặp `CARD-409`.

**Cách xử lý:**
- Kiểm tra `lockStatus` và `lockedAt` của thẻ trong **credit-card** (cards-team). Đây là nơi lưu trạng thái gốc và audit log gồm thời điểm, `customerId`, `cardId`, `channel` và `action`.
- Nếu là `CUSTOMER_LOCKED`: hướng dẫn khách mở khóa trên app (retail-mobile-app, qua retail-bff). Việc mở khóa cần xác thực bổ sung.
- Nếu là `BANK_LOCKED`: khách phải liên hệ ngân hàng. Cần tìm lý do khóa, vì tài liệu không nói rõ. Khóa do gian lận hoặc ngân hàng nằm ngoài phạm vi tài liệu này.
- **card-authorization** (cards-team) là nơi trả `CARD-423`, nên không cần sửa ở đây nếu trạng thái khóa đúng. Nó gọi `GET /cards/{cardId}/lock-status` của credit-card.

**Cần lưu ý:**
- Nếu khách khẳng định chưa khóa mà vẫn bị `CARD-423`, hãy đối chiếu audit log của credit-card. Kiểm tra xem có lệnh khóa nào không rõ nguồn không, và `lockStatus` có khớp với những gì app đang hiển thị không.
- Tài liệu chưa định nghĩa cách card-authorization xử lý khi credit-card timeout (500 ms) hoặc trả lỗi. Client ném lỗi, nhưng quyết định trả về chưa được quy định. Vì vậy, nếu nghi ngờ lỗi hệ thống thì cần hỏi cards-team.
- Đừng nhầm với `ACC-423` (tài khoản bị phong tỏa, team deposits) hay `PAY-422` (payments).
- Thông điệp hiển thị cho `CARD-423` do nghiệp vụ chốt, và tài liệu chưa có thông điệp này.

Nguồn: docs/khoa-mo-khoa-tam-thoi-the-tin-dung.md (kho tri thức team cards), catalog/credit-card
