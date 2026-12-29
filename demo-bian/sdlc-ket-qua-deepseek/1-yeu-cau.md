## 1. Yêu cầu nghiệp vụ

**Mục tiêu:** Khách hàng cá nhân tự khóa tạm thời và tự mở khóa thẻ tín dụng của mình ngay trên ứng dụng mobile banking; khi thẻ đang ở trạng thái khóa tạm thời, mọi giao dịch thẻ mới phát sinh phải bị từ chối với mã lỗi `CARD-423`.

### Phạm vi
- **Trong phạm vi:**
  - Thao tác khóa tạm thời thẻ tín dụng của khách hàng cá nhân trên app mobile.
  - Thao tác mở khóa thẻ tín dụng do chính khách hàng đó khóa tạm thời.
  - Hiển thị trạng thái khóa tạm thời của thẻ trên app mobile.
  - Từ chối cấp phép giao dịch thẻ mới khi thẻ đang khóa tạm thời, trả mã `CARD-423`.
- **Ngoài phạm vi:** khóa/mở khóa thẻ do ngân hàng hoặc back-office thực hiện (khóa vĩnh viễn do rủi ro, mất thẻ, khóa gian lận); khóa thẻ doanh nghiệp; báo mất thẻ/thay thế thẻ; thay đổi hạn mức.

### Các bên liên quan (tra từ system-map)
- `cards/credit-card` — nơi quản lý trạng thái thẻ tín dụng (cung cấp `credit-card-api`).
- `cards/card-authorization` — cấp phép giao dịch thời gian thực, hiện đã đọc trạng thái thẻ từ `credit-card-api`; là nơi trả `CARD-423`.
- `cards/card-clearing` — dùng `credit-card-api`, bị ảnh hưởng gián tiếp.
- `channels/retail-bff` — lớp API cho mobile cá nhân, đã dùng `cards/credit-card-api` và `party-authentication-api`.
- `channels/retail-mobile-app` — giao diện app mobile cá nhân.
- Thứ tự ảnh hưởng theo dependency: `credit-card` → `card-authorization` → `card-clearing` → `retail-bff` → `retail-mobile-app`.

### Quy tắc nghiệp vụ đã có liên quan (tra tài liệu)
- `cards/docs/cap-phep.md`: card-authorization kiểm tra **trạng thái thẻ**, hạn mức và điểm gian lận; tổng thời gian xử lý ≤ 800 ms; fraud-evaluation > 200 ms thì dùng luật dự phòng. Mã phản hồi hiện có: `51` không đủ hạn mức, `59` nghi ngờ gian lận. **Chưa có mã nào cho thẻ bị khóa** → `CARD-423` là mã mới cần bổ sung vào tài liệu này.
- `deposits/docs/phong-toa.md`: `ACC-423` = tài khoản bị phong tỏa toàn bộ; phong tỏa toàn bộ chặn mọi giao dịch ghi nợ nhưng vẫn nhận ghi có. Đây là tiền lệ quy ước mã `-423` cho trạng thái bị chặn (chỉ tham chiếu, khác đối tượng: tài khoản vs thẻ).
- `risk/docs/nguong-gian-lan.md`: điểm gian lận < 60 cho qua, 60–84 xác thực thêm, ≥ 85 chặn. Không thay đổi ngưỡng này.
- `channels/party-authentication`: đăng nhập, OTP, quản lý phiên — dùng cho xác thực khi thao tác khóa/mở khóa.
- **Chưa có tài liệu nào** quy định về thời hạn khóa tạm thời, số lần khóa/mở khóa, hay điều kiện mở khóa → ghi thành giả định bên dưới.

### Giả định (cần xác nhận với nghiệp vụ)
1. **Khóa tạm thời không tự động hết hạn**: thẻ chỉ được mở khóa khi khách hàng chủ động mở khóa. (Nếu nghiệp vụ muốn tự mở sau N ngày/phút cần bổ sung quy tắc, chưa có tài liệu hiện hành.)
2. **Phân biệt nguồn khóa**: chỉ thẻ đang khóa do *chính khách hàng tự khóa tạm thời* mới được tự mở khóa trên app. Thẻ bị khóa bởi ngân hàng/rủi ro/pháp lý thì khách hàng không mở khóa được trên app.
3. **Khóa tạm thời là khóa toàn bộ giao dịch thẻ mới** (không chia theo loại giao dịch/kênh/nguồn tiền).
4. **Chỉ chủ thẻ** (khách hàng cá nhân sở hữu thẻ, đang đăng nhập đúng phiên) được thao tác trên thẻ của mình; không áp dụng cho khách hàng doanh nghiệp.
5. **Xác thực lại khi thao tác**: yêu cầu OTP/xác thực của `party-authentication` cho cả khóa và mở khóa (mức xác thực cụ thể do nghiệp vụ/bảo mật chốt).
6. **Giao dịch đã cấp phép trước thời điểm khóa** (đang chờ đối soát/thanh toán) không bị ảnh hưởng; quy tắc chỉ áp cho **giao dịch thẻ mới**. Giao dịch hoàn tiền/ghi có vào thẻ đang khóa vẫn được ghi nhận (tương tự nguyên tắc "vẫn nhận ghi có" của phong tỏa tài khoản).
7. **Thao tác lặp**: khóa thẻ đã khóa, hoặc mở khóa thẻ đang hoạt động là thao tác không thay đổi trạng thái (idempotent) và phải trả kết quả rõ ràng, không gây lỗi hệ thống.
8. **Ghi nhật ký**: mọi lần khóa/mở khóa lưu lại ai làm, khi nào, trên thẻ nào và qua kênh nào (app mobile).
9. **Thông báo**: khách hàng nhận thông báo qua `channels/notification-hub` sau khi khóa/mở khóa thành công (kênh thông báo cụ thể chưa có tài liệu → giả định là thông báo đẩy/SMS).
10. Mã `CARD-423` là mã nghiệp vụ trả về cho kênh cấp phép, không phải mã phản hồi ISO 8583; việc ánh xạ sang mã phản hồi tổ chức thẻ là việc kỹ thuật, không thuộc phạm vi phân tích này.

## 2. Tiêu chí chấp nhận (kiểm thử được)

**Khóa tạm thời trên app**
1. Với thẻ tín dụng đang hoạt động thuộc khách hàng cá nhân đang đăng nhập, khi khách hàng thực hiện khóa tạm thời và xác thực thành công, trạng thái thẻ chuyển sang "khóa tạm thời" và app hiển thị trạng thái này ngay khi mở lại màn hình chi tiết thẻ.
2. Sau khi khóa tạm thời thành công, danh sách thẻ trên app hiển thị thẻ ở trạng thái khóa tạm thời (không còn hiển thị như thẻ đang hoạt động).
3. Nếu khách hàng không hoàn tất xác thực (hủy/sai OTP), trạng thái thẻ không thay đổi và app hiển thị thông báo thất bại, không nêu chi tiết kỹ thuật.
4. Khách hàng A không thể khóa thẻ thuộc khách hàng B: yêu cầu bị từ chối và trạng thái thẻ B không thay đổi.
5. Thao tác khóa tạm thời trên thẻ đã ở trạng thái khóa trả kết quả "thẻ đã ở trạng thái khóa", không phát sinh lỗi hệ thống và không tạo bản ghi trạng thái trùng lặp.
6. Mỗi lần khóa thành công có bản ghi nhật ký nêu thẻ, khách hàng, thời điểm, kênh = app mobile.
7. Sau khi khóa thành công, khách hàng nhận được thông báo về việc thẻ đã được khóa tạm thời. (Kiểm tra được nếu hệ thống gửi qua notification-hub.)

**Mở khóa trên app**
8. Với thẻ đang khóa tạm thời do chính khách hàng đó khóa, khi khách hàng thực hiện mở khóa và xác thực thành công, trạng thái thẻ trở về "đang hoạt động" và app hiển thị đúng trạng thái mới.
9. Với thẻ bị khóa bởi nguồn khác (ngân hàng/rủi ro/pháp lý), khách hàng không thể mở khóa trên app: app không cho thực hiện hoặc từ chối yêu cầu, trạng thái thẻ giữ nguyên là đang khóa.
10. Thao tác mở khóa trên thẻ đang hoạt động trả kết quả "thẻ đang hoạt động", không phát sinh lỗi hệ thống.
11. Khách hàng A không thể mở khóa thẻ của khách hàng B; trạng thái thẻ B không thay đổi.
12. Hủy/sai xác thực khi mở khóa thì thẻ vẫn giữ trạng thái khóa tạm thời.
13. Mỗi lần mở khóa thành công có bản ghi nhật ký và khách hàng nhận được thông báo.

**Từ chối giao dịch với CARD-423**
14. Khi thẻ đang khóa tạm thời, mọi yêu cầu cấp phép giao dịch mới trên thẻ đó (thanh toán tại POS, thanh toán trực tuyến, rút tiền) đều bị từ chối và trả mã `CARD-423`.
15. Khi thẻ đang khóa tạm thời, không có giao dịch mới nào được ghi nhận/giữ hạn mức cho thẻ đó.
16. Ngay sau khi khách hàng mở khóa thành công, giao dịch thẻ mới trên thẻ đó được cấp phép bình thường (không còn trả `CARD-423`) và tuân theo các kiểm tra hiện có (hạn mức, gian lận).
17. Giao dịch đã được cấp phép trước thời điểm khóa vẫn được xử lý/đối soát bình thường, không bị từ chối với `CARD-423`.
18. Giao dịch hoàn tiền/ghi có cho thẻ đang khóa tạm thời vẫn được ghi nhận, không bị từ chối với `CARD-423`.
19. `CARD-423` chỉ được trả khi lý do từ chối là thẻ đang khóa tạm thời; các lý do khác giữ nguyên mã hiện hành (ví dụ `51` không đủ hạn mức, `59` nghi ngờ gian lận) — kiểm tra được bằng một giao dịch thẻ đang hoạt động vượt hạn mức vẫn trả `51`.
20. Thời gian xử lý một yêu cầu cấp phép khi thẻ đang khóa tạm thời không vượt quá 800 ms, và việc kiểm tra trạng thái khóa vẫn thực hiện được khi `fraud-evaluation` quá 200 ms (dùng luật dự phòng) — theo `cards/docs/cap-phep.md`.
21. Thao tác khóa trên app có hiệu lực với giao dịch phát sinh ngay sau đó: một giao dịch gửi đến cấp phép sau khi khóa thành công phải nhận `CARD-423` (không có khoảng trễ khiến giao dịch vẫn được cho qua).

**Cập nhật tài liệu**
22. `cards/docs/cap-phep.md` được bổ sung mô tả mã `CARD-423` = thẻ đang khóa tạm thời, và quy tắc kiểm tra trạng thái khóa trước khi cấp phép.
23. Tài liệu nghiệp vụ về khóa/mở khóa thẻ tạm thời (phạm vi, ai được làm, nguồn khóa, điều kiện mở khóa) được tạo mới để thay thế các giả định ở mục 1 sau khi nghiệp vụ xác nhận.

## Tiêu chí chấp nhận
- Thẻ tín dụng đang hoạt động của khách hàng cá nhân đang đăng nhập: khóa tạm thời thành công (đã xác thực) thì trạng thái thẻ chuyển sang khóa tạm thời và app hiển thị đúng trạng thái này khi mở lại màn hình chi tiết thẻ.
- Danh sách thẻ trên app hiển thị thẻ ở trạng thái khóa tạm thời sau khi khóa thành công.
- Khách hàng hủy hoặc xác thực sai khi khóa thẻ: trạng thái thẻ không đổi, app báo thất bại và không lộ chi tiết kỹ thuật.
- Khách hàng A không thể khóa thẻ của khách hàng B: yêu cầu bị từ chối, trạng thái thẻ B không đổi.
- Khóa tạm thời một thẻ đã đang khóa: trả kết quả 'thẻ đã ở trạng thái khóa', không lỗi hệ thống, không tạo bản ghi trạng thái trùng.
- Mỗi lần khóa thành công có bản ghi nhật ký gồm thẻ, khách hàng, thời điểm, kênh = app mobile.
- Sau khi khóa thành công, khách hàng nhận được thông báo rằng thẻ đã được khóa tạm thời.
- Thẻ đang khóa tạm thời do chính khách hàng đó khóa: mở khóa thành công (đã xác thực) thì trạng thái thẻ trở về đang hoạt động và app hiển thị đúng.
- Thẻ bị khóa bởi nguồn khác (ngân hàng/rủi ro/pháp lý): khách hàng không mở khóa được trên app, trạng thái thẻ giữ nguyên là đang khóa.
- Mở khóa một thẻ đang hoạt động: trả kết quả 'thẻ đang hoạt động', không lỗi hệ thống.
- Khách hàng A không thể mở khóa thẻ của khách hàng B: yêu cầu bị từ chối, trạng thái thẻ B không đổi.
- Hủy hoặc xác thực sai khi mở khóa: thẻ vẫn giữ trạng thái khóa tạm thời.
- Mỗi lần mở khóa thành công có bản ghi nhật ký và khách hàng nhận được thông báo.
- Thẻ đang khóa tạm thời: mọi giao dịch thẻ mới (POS, thanh toán trực tuyến, rút tiền) bị từ chối với mã CARD-423.
- Thẻ đang khóa tạm thời: không có giao dịch thẻ mới nào được ghi nhận hoặc giữ hạn mức cho thẻ đó.
- Ngay sau khi mở khóa thành công, giao dịch thẻ mới trên thẻ đó được cấp phép bình thường, không còn trả CARD-423.
- Giao dịch đã được cấp phép trước thời điểm khóa vẫn được xử lý và đối soát bình thường, không bị từ chối với CARD-423.
- Giao dịch hoàn tiền/ghi có cho thẻ đang khóa tạm thời vẫn được ghi nhận, không bị từ chối với CARD-423.
- Mã CARD-423 chỉ trả khi lý do từ chối là thẻ đang khóa tạm thời; lý do khác giữ nguyên mã hiện hành (kiểm tra: giao dịch thẻ đang hoạt động vượt hạn mức vẫn trả 51).
- Thời gian xử lý yêu cầu cấp phép khi thẻ đang khóa tạm thời không vượt quá 800 ms, và kiểm tra trạng thái khóa vẫn hoạt động khi fraud-evaluation quá 200 ms (dùng luật dự phòng).
- Thao tác khóa trên app có hiệu lực ngay: giao dịch gửi đến cấp phép sau khi khóa thành công nhận CARD-423, không có khoảng trễ khiến giao dịch vẫn được cho qua.
- cards/docs/cap-phep.md được bổ sung mô tả mã CARD-423 = thẻ đang khóa tạm thời và quy tắc kiểm tra trạng thái khóa trước khi cấp phép.
- Tài liệu nghiệp vụ về khóa/mở khóa thẻ tạm thời được tạo mới, ghi rõ phạm vi, đối tượng được thao tác, phân biệt nguồn khóa và điều kiện mở khóa sau khi nghiệp vụ xác nhận các giả định.