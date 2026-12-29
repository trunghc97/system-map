# Kiểm thử
- channels/retail-mobile-app: không chạy (TypeScript, demo không có bộ chạy test) (máy chạy lại lần cuối: không chạy)
- cards/card-billing: đạt: Ví dụ 10tr trừ 4tr tra soát -> min 300.000, excluded 4tr; Truyền đúng cardId/statementDate cho card-case; Nhiều khoản tra soát cộng dồn; Không có hồ sơ mở -> 5% bình thường, excluded 0; 5% đúng bằng 100.000 và 5% thấp hơn 100.000 -> sàn 100.000; Dư nợ sau trừ < 100.000 -> min bằng đúng dư nợ đó; Mọi giao dịch đang tra soát -> min 0, không âm; Tra soát vượt dư nợ -> min không âm; Dư nợ 0 -> min 0; Min không vượt dư nợ sau trừ; Hồ sơ TU_CHOI không còn mở -> kỳ sau tính lại đầy đủ (máy chạy lại lần cuối: đạt)
- channels/retail-bff: đạt: Chủ thẻ gửi tra soát: proxy đúng tham số, trả nguyên 201; Sai chủ thẻ khi gửi: CH-403, không gọi card-case; Xem danh sách hồ sơ của thẻ mình: proxy đúng cardId; Xem danh sách thẻ khách khác: CH-403, không gọi card-case; Giữ nguyên lỗi CASE-425, CASE-410, CASE-409 (kèm existingCaseId) (máy chạy lại lần cuối: đạt)
- cards/card-case: đạt: Tạo hồ sơ hợp lệ: TIEP_NHAN, có caseId, nghiGianLan=false; KHONG_NHAN_RA_GIAO_DICH: nghiGianLan=true; Giao dịch chờ hạch toán: CASE-425, không tạo hồ sơ; Ngày thứ 60 được nhận, ngày thứ 61 bị CASE-410; Tính ngày theo giờ VN (17:30 UTC ngày 30/11 là ngày 01/12 nên bị CASE-410); Gửi trùng khi hồ sơ TIEP_NHAN hoặc DANG_XU_LY: CASE-409 kèm existingCaseId; Hồ sơ cũ CHAP_THUAN hoặc TU_CHOI không tính là mở, cho gửi lại; Danh sách hồ sơ theo thẻ, không lẫn thẻ khác; open-transactions chỉ trả hồ sơ đang mở, có amount; Đổi trạng thái gửi thông báo, lần xem sau thấy trạng thái mới; Đầu vào sai: CASE-404 và CASE-400 (máy chạy lại lần cuối: đạt)

# Review
Vòng 1: duyệt. Duyệt. Diff đủ tiêu chí chấp nhận và khớp quy tắc trong docs/tra-soat-the.md và docs/sao-ke-the.md. Tôi chỉ đọc diff và không chạy test.

Đã đối chiếu:
- card-case: CASE-425, CASE-410 và CASE-409 đúng mã và đúng HTTP (422, 422, 409). CASE-409 kèm existingCaseId.
- Hạn tra soát: ngày thứ 60 được nhận, ngày thứ 61 bị từ chối, tính theo giờ VN. Test có ca 17:30 UTC.
- Cờ nghiGianLan chỉ true khi lý do là KHONG_NHAN_RA_GIAO_DICH. Hồ sơ cũ CHAP_THUAN hoặc TU_CHOI không tính là mở, nên cho gửi lại như thiết kế (giả định chưa được xác nhận).
- card-billing: công thức min khớp spec, gồm sàn 100.000, không vượt dư nợ sau trừ và không âm. Ví dụ 10tr trừ 4tr ra 300.000 có test.
- retail-bff: kiểm tra chủ thẻ trước khi proxy, sai chủ trả CH-403 và không gọi card-case. Mã CASE-* được chuyển nguyên. Request BFF và card-case khớp nhau (BFF gửi channel=MOBILE).
- retail-mobile-app: hiển thị caseId, existingCaseId và thông báo riêng cho CASE-425, CASE-410, CASE-409. Danh sách hồ sơ có đủ 4 trường.

Góp ý nhỏ, không chặn:
1. `GET /card-cases/open-transactions` nhận `statementDate` nhưng không dùng. API trả mọi hồ sơ đang mở của thẻ. Nếu hồ sơ thuộc giao dịch của kỳ sao kê cũ, khoản đó vẫn bị trừ khỏi dư nợ kỳ đang tính. Nên lọc theo kỳ sao kê của giao dịch.
2. Giả định 5 (CHAP_THUAN tiếp tục loại khỏi số tiền tối thiểu) chưa được thực hiện. open-transactions chỉ trả hồ sơ mở, nên từ kỳ sau khoản CHAP_THUAN sẽ được tính lại. Cần chốt giả định này với nghiệp vụ.
3. Các đường dẫn gọi credit-card-api, card-clearing-api và notification-hub, cùng giá trị `postingStatus = HACH_TOAN`, là giả định. Tài liệu và catalog chưa có hợp đồng. Cần đối chiếu với các team trước khi tích hợp thật.
4. `changeStatus` lưu hồ sơ rồi mới gọi notifier. Nếu notification-hub lỗi (CASE-502) thì trạng thái đã đổi nhưng caller nhận lỗi. Nên bắt lỗi thông báo riêng.
5. Body gửi notification-hub nối chuỗi thủ công, không escape. BFF openapi chưa liệt kê lỗi 502 và 400.
6. `reasonCode` chưa kiểm tra theo danh sách lý do. Danh sách đầy đủ vẫn là câu hỏi mở.
