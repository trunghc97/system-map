# Kiểm thử
- channels/retail-mobile-app: không chạy (TypeScript, demo không có bộ chạy test) (máy chạy lại lần cuối: không chạy)
- channels/retail-bff: đạt: Giữ nguyên các test vòng trước (khóa, mở khóa, idempotent, 401, CARD-4031, ánh xạ lỗi, danh sách/chi tiết); Xác thực bổ sung nhận đúng phiên, customerId lấy từ phiên và authToken; Xác thực bổ sung chạy trước khi gọi credit-card; Danh sách và chi tiết thẻ dùng customerId của phiên; Thẻ BANK_LOCKED trả 409 CARD-409 khi khóa và khi mở khóa; Mở khóa thẻ đang hoạt động trả thành công (idempotent); Khóa thẻ của người khác trả CARD-403, không có thẻ trả CARD-404 (máy chạy lại lần cuối: đạt)
- cards/card-authorization: đạt: Giữ nguyên AuthorizationServiceTest: khóa CARD-423 cho POS/ONLINE/ATM, BANK_LOCKED, không phụ thuộc hạn mức/fraud, không gọi limit/fraud, mở khóa về luồng thường, giao dịch trước khóa giữ nguyên, chỉ đọc thẻ 1 lần, <800ms, hằng số CARD-423; Thêm HttpCreditCardClientTest (server HTTP giả): đọc NONE/CUSTOMER_LOCKED/BANK_LOCKED; Gọi đúng GET /cards/{cardId}/lock-status, không gửi customerId; 404 -> CardNotFoundException -> DECLINED CARD-404; Thẻ khóa qua HTTP -> CARD-423; Lỗi 500 hoặc thiếu lockStatus bị báo lỗi, không mặc định NONE (máy chạy lại lần cuối: đạt)
- cards/credit-card: đạt: Khóa thẻ hoạt động, đọc sau ghi thấy CUSTOMER_LOCKED; Mở khóa về NONE và xóa lockedAt; Idempotent: LOCK lặp hoặc UNLOCK lặp trả changed=false, không lưu, không audit, giữ lockedAt gốc; CARD-403 khi không phải chủ thẻ, kiểm tra chủ thẻ trước 409 và 422; CARD-409 khi thẻ BANK_LOCKED, trạng thái giữ nguyên; CARD-404 khi không có thẻ; 422 khi không phải thẻ tín dụng cá nhân; CARD-400 khi action không hợp lệ; Audit log đủ thời điểm, khách, thẻ, kênh, action; Danh sách thẻ có lockStatus và chỉ gồm thẻ của khách; GET /cards/{id} phản ánh ngay sau khóa/mở khóa và trả BANK_LOCKED; GET /cards/{id}/lock-status nội bộ không cần customerId, 404 CARD-404 (máy chạy lại lần cuối: đạt)

# Review
Vòng 1: chưa duyệt. Phần lớn diff khớp thiết kế: hợp đồng PUT lock-status, mã lỗi, idempotent, audit log, CARD-423 chạy trước hạn mức và fraud, app xử lý BANK_LOCKED. Có một lỗi chặn: BFF GET /retail/cards/{cardId} không kiểm tra được quyền sở hữu thẻ, vì credit-card GET /cards/{cardId} không nhận customerId, không trả owner và không có 403. Điều này vi phạm tiêu chí chỉ thấy thẻ của chính mình. Góp ý nhỏ: credit-card nên kiểm tra chủ thẻ (403) trước loại thẻ (422) để không lộ loại thẻ. OpenAPI của credit-card thiếu response 400/CARD-400 và mã 422 chưa chốt. requestId chưa được credit-card dùng để chống lặp, nhưng thao tác vẫn idempotent theo trạng thái đích.
- cards/credit-card: GET /cards/{cardId} không nhận customerId và không có 403. Cần thêm tham số customerId (query hoặc header), trả 403 CARD-403 nếu không phải chủ thẻ, và cập nhật openapi.yaml cùng CardLockService.getCard cùng test. Cũng nên kiểm tra chủ thẻ trước kiểm tra personalCredit trong changeLock, và khai báo 400 trong openapi.
- channels/retail-bff: Sau khi credit-card hỗ trợ kiểm tra chủ thẻ ở GET, đảm bảo BFF getCard truyền customerId lấy từ phiên và ánh xạ 403 thành CARD-403. Thêm test xác nhận khách không xem được thẻ người khác ở detail. Chỉ trả list và detail của đúng customerId.

Vòng 2: chưa duyệt. Luồng khóa/mở khóa (idempotent, kiểm tra chủ thẻ, CARD-409 cho BANK_LOCKED, audit, ánh xạ lỗi BFF, UI app) đúng thiết kế. Có 2 lỗi thật ở GET /cards/{cardId} của credit-card, làm sai tiêu chí "chỉ thấy thẻ của mình" và làm card-authorization không gọi được.

Góp ý nhỏ, không chặn:
- BFF dùng `Instant.now()` cho `updatedAt` khi mở khóa. Nên lấy mốc thời gian từ credit-card.
- Test của card-authorization không kiểm tra thời gian 800 ms. Chấp nhận được vì không có lời gọi mạng mới.
- `AuthorizationService` tự khai báo lại `LockStatus` và `Card` thay vì dùng model chung. Chấp nhận được trong demo.
- BFF chưa có xử lý Idempotency-Key ở tầng BFF. Hiện chỉ chuyển nó làm `requestId`, và credit-card không dùng `requestId` để chống lặp. Việc này vẫn an toàn nhờ idempotent theo trạng thái.
- BANK_LOCKED bị từ chối CARD-423 là hợp lý.
- `GET /cards` ở credit-card chưa có test trường hợp lỗi 400 khi thiếu customerId.
- cards/credit-card: `CardLockService.getCard(cardId)` không nhận `customerId` và không gọi `checkOwner`. Trong khi `openapi.yaml` khai báo `GET /cards/{cardId}` yêu cầu `customerId` và trả 403 CARD-403 khi không phải chủ thẻ. Hậu quả là khách A đọc được `lockStatus` và `lockedAt` thẻ của khách B qua BFF `GET /retail/cards/{cardId}`, nên CARD-403 của BFF không bao giờ xảy ra. Sai tiêu chí "khách hàng chỉ thấy và thao tác được trên thẻ của chính mình". Cần sửa: thêm tham số `customerId`, gọi `checkOwner` và thêm test 403. Cần có đường đọc riêng cho card-authorization (xem lỗi bên dưới).
- cards/credit-card: Hợp đồng `GET /cards/{cardId}` đặt `customerId` là bắt buộc (400 nếu thiếu). Nhưng `CreditCardClient.getCard(cardId)` của card-authorization chỉ truyền `cardId`, vì cấp phép không có customerId của khách. Khi chạy thật, card-authorization sẽ nhận 400 và không đọc được `lockStatus`, nên CARD-423 không hoạt động. Cần thống nhất hợp đồng. Phương án khuyến nghị: giữ `GET /cards/{cardId}` với `customerId` bắt buộc cho BFF, và thêm endpoint nội bộ cho cấp phép, ví dụ `GET /cards/{cardId}/lock-status` không cần `customerId`. Sau đó card-authorization gọi endpoint này.
- cards/card-authorization: `CreditCardClient.getCard(cardId)` phải khớp với endpoint đã thống nhất ở credit-card (hiện đang lệch hợp đồng). Cần cập nhật theo endpoint đọc nội bộ mới, rồi sửa Javadoc "GET /cards/{cardId}" và test tương ứng.

Vòng 3: chưa duyệt. Hợp đồng card-authorization → credit-card không khớp nên chưa duyệt. card-authorization gọi GET /cards/{cardId} chỉ với cardId, trong khi credit-card yêu cầu customerId (thiếu thì 400, sai chủ thẻ thì 403). Vì vậy authorization không đọc được lockStatus và không từ chối được bằng CARD-423. Credit-card đã có GET /cards/{cardId}/lock-status cho mục đích này nhưng không được dùng. Phần credit-card, retail-bff và retail-mobile-app khớp với thiết kế. Góp ý nhỏ: chuẩn hóa mã 422 thành CARD-422 và thêm vào openapi BFF; Idempotency-Key chưa được dùng thật; updatedAt khi unlock hoặc không đổi nên lấy từ credit-card; thông báo push/SMS cần nghiệp vụ xác nhận.
- cards/card-authorization: CreditCardClient.getCard gọi GET /cards/{cardId} không có customerId, nhưng credit-card bắt buộc customerId (400/403). Đổi sang GET /cards/{cardId}/lock-status (endpoint nội bộ không cần customerId) hoặc thống nhất lại hợp đồng với credit-card. Cập nhật openapi/mô tả và thêm test hợp đồng cho lời gọi này.
- cards/credit-card: Cần thống nhất với card-authorization về endpoint đọc lockStatus. Nếu giữ GET /cards/{cardId} làm đường đọc cho authorization thì phải bỏ yêu cầu customerId bắt buộc cho đường nội bộ. Nếu dùng /lock-status thì giữ nguyên và ghi rõ trong tài liệu.

Vòng 4: duyệt. Duyệt. Hợp đồng giữa các repo khớp nhau:
- card-authorization gọi `GET /cards/{cardId}/lock-status` chỉ với cardId. credit-card đã thêm endpoint này, trả `{cardId, lockStatus, lockedAt}` và 404 CARD-404.
- BFF gọi `PUT /cards/{cardId}/lock-status` với `action`, `customerId`, `channel=MOBILE_APP`, `requestId`, và `GET /cards/{cardId}?customerId=` như thiết kế.
- BFF ánh xạ đúng CARD-403, CARD-404 và CARD-409. CARD-4031 và AUTH-401 do BFF tự sinh. App xử lý đủ các mã này.

Tiêu chí chấp nhận đã đạt:
- Idempotent (`changed=false`), không ghi audit khi không đổi trạng thái.
- Kiểm tra chủ thẻ trước 409/422.
- BANK_LOCKED không mở được.
- CARD-423 chạy trước hạn mức và fraud, cho cả 3 kênh, chỉ gọi credit-card một lần.
- Lỗi mạng hoặc 5xx không bị coi là NONE (không fail-open).
- Xác thực bổ sung chạy trước khi gọi credit-card.
- Luồng bù trừ không bị đụng tới.

Góp ý nhỏ, không chặn:
1. `CARD-422`, `CARD-423` và `CARD-4031` chưa có trong tài liệu danh mục mã. Cần cards-team đăng ký chính thức. Mã 422 hiện là `"422"` trần.
2. `GET /cards/{cardId}/lock-status` không kiểm tra customerId và chưa có cơ chế chặn truy cập từ bên ngoài. Cần giới hạn bằng mạng nội bộ hoặc xác thực service-to-service.
3. Idempotency-Key chỉ được truyền xuống làm `requestId`, chưa dùng để chống lặp. Hiện vẫn an toàn vì thao tác đã idempotent theo trạng thái.
4. `updatedAt` của BFF dùng `Instant.now()` khi mở khóa, và dùng `lockedAt` gốc khi khóa lặp. Hơi lệch ngữ nghĩa.
5. OpenAPI của BFF chưa ghi mã 422 và 400.
6. authToken chưa gắn với hành động hoặc thẻ cụ thể. Nên xem lại khi chốt chính sách xác thực bổ sung.
7. Thông báo push/SMS chưa có, đúng như thiết kế ghi.
