## Thiết kế khóa/mở khóa tạm thời thẻ tín dụng

**Luồng:** retail-mobile-app → retail-bff → credit-card (nguồn sự thật trạng thái khóa). card-authorization đọc trạng thái từ credit-card và từ chối CARD-423 trước mọi kiểm tra khác.

### Mô hình trạng thái (credit-card)
Thêm trường `lockStatus` ∈ {`NONE`, `CUSTOMER_LOCKED`, `BANK_LOCKED`} cùng `lockedAt` (ISO-8601). Chỉ `NONE` ↔ `CUSTOMER_LOCKED` do khách đổi. `BANK_LOCKED` (do ngân hàng/gian lận) nằm ngoài phạm vi và không được khách mở.
Trường này chỉ thêm mới vào response hiện có (tương thích ngược), nên card-clearing không bị ảnh hưởng.

### 1. App → BFF (retail-bff-api)
- `POST /retail/cards/{cardId}/lock`
- `POST /retail/cards/{cardId}/unlock`
- Header: `Authorization` (phiên), `Idempotency-Key`.
- Body: `{ "authToken": "<token xác thực bổ sung OTP/sinh trắc từ party-authentication>" }`
- 200: `{ "cardId", "lockStatus": "CUSTOMER_LOCKED|NONE", "updatedAt" }`
- Lỗi:
  - 401 `AUTH-401`: phiên không hợp lệ.
  - 403 `CARD-403`: thẻ không thuộc khách.
  - 403 `CARD-4031`: xác thực bổ sung thất bại hoặc bị hủy, trạng thái giữ nguyên.
  - 409 `CARD-409`: thẻ `BANK_LOCKED`. Khi mở khóa, app hiển thị hướng dẫn liên hệ ngân hàng.
  - 404 `CARD-404`: không có thẻ.
- `GET /retail/cards` và `GET /retail/cards/{cardId}` trả thêm `lockStatus`, `lockedAt`.
- BFF làm hai việc: xác thực `authToken` với party-authentication (xác thực bổ sung theo chính sách hiện hành), rồi lấy customerId từ phiên và gọi credit-card.

### 2. BFF → credit-card (credit-card-api)
- `PUT /cards/{cardId}/lock-status`
- Body: `{ "action": "LOCK|UNLOCK", "customerId", "channel": "MOBILE_APP", "requestId" }`
- 200: `{ "cardId", "lockStatus", "lockedAt", "changed": true|false }`
- Idempotent: LOCK khi đã `CUSTOMER_LOCKED`, hoặc UNLOCK khi đã `NONE`, trả 200 với `changed=false`.
- Lỗi:
  - 403 `CARD-403`: customerId không phải chủ thẻ.
  - 409 `CARD-409`: `BANK_LOCKED`.
  - 404 `CARD-404`.
  - 422: thẻ không phải thẻ tín dụng cá nhân.
- Ghi audit log mỗi lần đổi trạng thái: thời điểm, customerId, cardId, channel, action.
- `GET /cards/{cardId}` (đã có) trả thêm `lockStatus`. Cập nhật có hiệu lực ngay, đọc sau ghi là nhất quán, không cache quá 1s, nên đạt SLA ≤5s.
- Khi thẻ khóa, sao kê, dư nợ và thanh toán dư nợ vẫn hoạt động như cũ, không đổi.

### 3. card-authorization
- Sau khi lấy thẻ từ credit-card, nếu `lockStatus != NONE` thì từ chối ngay:
  `{ "decision": "DECLINED", "code": "CARD-423" }`.
- Bước này chạy trước kiểm tra hạn mức và fraud, nên kết quả không phụ thuộc hạn mức hay điểm gian lận. Có thể bỏ qua các lời gọi limit-service và fraud-evaluation để giảm thời gian.
- Áp dụng cho POS, online và ATM. Không thêm lời gọi mạng mới nên vẫn ≤800 ms.
- Giao dịch đã cấp phép trước đó không bị đụng tới. Luồng bù trừ của card-clearing không kiểm tra khóa.
- Đăng ký `CARD-423` vào danh mục mã lỗi. Thông điệp hiển thị do nghiệp vụ chốt.

### Giả định chờ xác nhận
- OTP hay sinh trắc, và chính sách xác thực bổ sung.
- Thông báo push/SMS: chưa đưa vào phạm vi. Nếu có, credit-card hoặc BFF gọi channels/notification-hub, đây là quan hệ mới và cần bổ sung.
- Thu phí/khoản thu định kỳ do ngân hàng tự ghi không bị chặn (không đi qua cấp phép).
- Giới hạn số lần khóa/mở khóa: chưa áp dụng.

## Repo cần sửa
- cards/credit-card: Thêm lockStatus/lockedAt vào model thẻ. Thêm PUT /cards/{cardId}/lock-status (LOCK/UNLOCK, idempotent, kiểm tra chủ thẻ, chặn BANK_LOCKED với CARD-409). Ghi audit log. Trả lockStatus trong GET /cards/{cardId} và danh sách thẻ. Trường mới chỉ thêm, không phá hợp đồng cũ.
- cards/card-authorization: Đọc lockStatus từ credit-card. Nếu khác NONE thì từ chối ngay với CARD-423, trước kiểm tra hạn mức và fraud, cho mọi kênh POS/online/ATM. Đăng ký mã CARD-423. Đảm bảo tổng thời gian ≤800 ms. Thêm test cho khóa, mở khóa và giao dịch đã cấp phép trước đó.
- channels/retail-bff: Thêm POST /retail/cards/{cardId}/lock và /unlock. Xác thực authToken bổ sung qua party-authentication. Lấy customerId từ phiên và gọi PUT lock-status của credit-card. Ánh xạ lỗi CARD-403, CARD-4031, CARD-409, CARD-404. Trả lockStatus trong API danh sách và chi tiết thẻ.
- channels/retail-mobile-app: Thêm nút Khóa thẻ/Mở khóa trên màn hình thẻ tín dụng, kèm luồng OTP/sinh trắc. Hiển thị trạng thái Đang khóa. Xử lý lỗi: xác thực thất bại hoặc bị hủy thì giữ nguyên trạng thái. Với BANK_LOCKED thì ẩn hoặc vô hiệu nút Mở khóa và hiện hướng dẫn liên hệ ngân hàng. Giữ nguyên chức năng xem sao kê, dư nợ và thanh toán dư nợ khi thẻ khóa.

## Chốt lại sau review 3 (thay thế phần mâu thuẫn ở trên)
## Chốt hợp đồng card-authorization → credit-card

**Phương án duy nhất:** card-authorization đọc trạng thái khóa qua `GET /cards/{cardId}/lock-status`. Endpoint này đã có ở credit-card, là đường nội bộ, không cần `customerId`.

- **Đường dẫn:** `GET /cards/{cardId}/lock-status`.
- **Tham số:** chỉ `cardId` ở path. Không có `customerId`.
- **Phản hồi 200:** `{ "cardId", "lockStatus": "NONE|CUSTOMER_LOCKED|BANK_LOCKED", "lockedAt" }`.
- **Mã lỗi:** `404 CARD-404` nếu không có thẻ. Tài liệu hiện có không ghi mã nào khác cho đường này.
- **Ai gọi:** chỉ card-authorization. BFF và app tiếp tục dùng `GET /cards/{cardId}?customerId=...`, vẫn bắt buộc `customerId`.
- **Kết quả cấp phép:** `lockStatus != NONE` thì trả `DECLINED` kèm `CARD-423`, trước kiểm tra hạn mức và fraud.

**Lý do chọn:** giữ `customerId` bắt buộc ở `GET /cards/{cardId}` để chặn đọc chéo chủ thẻ, và credit-card đã có sẵn endpoint này nên không phải đổi hợp đồng. Có thay đổi hợp đồng thì card-clearing, nơi cũng gọi credit-card-api, sẽ bị ảnh hưởng.

**Về mã lỗi:**
- `CARD-423` giữ nguyên.
- Tìm trong kho tri thức không thấy mã `CARD-*` nào được ghi, nên tôi không chốt gì thêm về danh mục mã. Hai mã tương tự là `ACC-423` (deposits) và `PAY-422` (payments), và chúng thuộc team khác.
- Góp ý của reviewer về `CARD-422` là đổi mã. Credit-card đã đổi `422` thành `CARD-422` trong diff, nhưng mã này chưa có trong tài liệu. Vì vậy tôi hoãn đổi mã. Đề nghị cards-team xác nhận trước khi đưa vào BFF. Hiện BFF vẫn chuyển tiếp `422` như cũ.

**Ngoài phạm vi, không sửa:** `Idempotency-Key`, `updatedAt` và thông báo push/SMS. Đây là góp ý nhỏ, không thuộc hợp đồng bị lệch.

**Không cần sửa:** retail-bff và retail-mobile-app khớp thiết kế.