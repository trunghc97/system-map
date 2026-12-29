## Yêu cầu: Khách hàng cá nhân tự khóa/mở khóa tạm thời thẻ tín dụng trên app mobile

**Mục tiêu:** Khách hàng cá nhân chủ động khóa tạm thời và mở khóa thẻ tín dụng của mình ngay trên app mobile. Khi thẻ đang khóa, mọi giao dịch thẻ mới bị từ chối với mã lỗi `CARD-423`.

**Tra cứu tài liệu hiện có**
- `cards/docs/cap-phep.md`: card-authorization đã kiểm tra trạng thái thẻ, hạn mức và điểm gian lận. Tổng thời gian cấp phép không quá 800 ms.
- Chưa có tài liệu nào về chức năng khóa/mở khóa thẻ do khách hàng tự thực hiện.
- Chưa có tài liệu nào định nghĩa mã `CARD-423`. Mã gần giống là `ACC-423` (tài khoản bị phong tỏa toàn bộ, `deposits/docs/phong-toa.md`), nhưng đây là mã của tài khoản, không phải của thẻ.

**Phạm vi:** Khách hàng cá nhân, thẻ tín dụng, kênh app mobile. Gồm các việc khóa tạm thời, mở khóa, và từ chối giao dịch mới khi thẻ đang khóa.

**Ngoài phạm vi:** Khóa vĩnh viễn hoặc báo mất thẻ, khóa do ngân hàng hoặc do gian lận, thẻ doanh nghiệp, kênh khác ngoài app mobile.

**Giả định cần xác nhận**
1. Khách hàng chỉ khóa/mở khóa được thẻ của chính mình, sau khi đã đăng nhập.
2. Khóa và mở khóa là thao tác nhạy cảm, nên cần xác thực bổ sung (OTP hoặc sinh trắc học) theo chính sách hiện hành của party-authentication. Chưa có tài liệu quy định, cần xác nhận.
3. "Giao dịch thẻ mới" là các yêu cầu cấp phép phát sinh sau thời điểm khóa. Giao dịch đã được cấp phép trước đó không bị hủy, và việc bù trừ/quyết toán của chúng vẫn chạy bình thường.
4. Thẻ đang khóa vẫn xem được sao kê và dư nợ, và vẫn thanh toán dư nợ được.
5. Các khoản thu định kỳ hoặc phí do ngân hàng tự ghi (không phải giao dịch do chủ thẻ phát sinh) có bị chặn hay không là điểm chưa rõ. Tạm giả định chỉ chặn giao dịch thanh toán/rút tiền phát sinh qua cấp phép thẻ.
6. Khóa/mở khóa có hiệu lực gần như tức thời, tối đa vài giây.
7. Mã lỗi `CARD-423` là mã mới cần đăng ký. Thông điệp hiển thị cho khách hàng sẽ do nghiệp vụ chốt.
8. Khi thẻ đã bị ngân hàng khóa (ví dụ do gian lận), khách hàng không được tự mở khóa. Cần xác nhận cách app hiển thị trường hợp này.
9. Có gửi thông báo (push/SMS) cho khách hàng khi khóa/mở khóa. Cần xác nhận.

**Câu hỏi mở:** Có giới hạn số lần khóa/mở khóa trong một khoảng thời gian không? Có ghi nhật ký kiểm toán không (giả định là có)?

## Tiêu chí chấp nhận
- Cho khách hàng cá nhân đã đăng nhập và có thẻ tín dụng đang hoạt động: khi chọn Khóa thẻ và xác thực thành công, trạng thái thẻ chuyển sang Đang khóa và app hiển thị trạng thái này.
- Cho thẻ ở trạng thái Đang khóa: mọi giao dịch thẻ mới (POS, online, rút tiền ATM) đều bị từ chối với mã lỗi CARD-423.
- Cho thẻ ở trạng thái Đang khóa: kết quả từ chối giao dịch không phụ thuộc hạn mức còn lại hay điểm gian lận, và luôn trả CARD-423.
- Cho thẻ Đang khóa: khi khách hàng chọn Mở khóa và xác thực thành công, trạng thái thẻ chuyển về Hoạt động, và giao dịch mới sau thời điểm đó được xử lý theo luồng cấp phép bình thường.
- Giao dịch đã được cấp phép trước thời điểm khóa vẫn được bù trừ và hạch toán bình thường, không bị hủy do khóa thẻ.
- Thao tác khóa hoặc mở khóa có hiệu lực không quá 5 giây kể từ khi xác nhận (giá trị đề xuất, cần xác nhận). Mọi giao dịch gửi tới sau thời điểm đó đều theo trạng thái mới.
- Việc kiểm tra trạng thái khóa không làm tổng thời gian cấp phép vượt 800 ms.
- Khi xác thực bổ sung thất bại hoặc bị hủy, trạng thái thẻ giữ nguyên và app hiển thị thông báo lỗi phù hợp.
- Khách hàng chỉ thấy và thao tác được trên thẻ của chính mình. Yêu cầu khóa/mở khóa thẻ của người khác bị từ chối.
- Cho thẻ đã bị ngân hàng khóa (không phải khách hàng tự khóa): khách hàng không thực hiện được Mở khóa trên app, và app hiển thị thông báo hướng dẫn liên hệ ngân hàng.
- Khi thẻ Đang khóa: khách hàng vẫn xem được sao kê và dư nợ, và vẫn thanh toán dư nợ được (theo giả định 4).
- Gửi khóa khi thẻ đã khóa, hoặc gửi mở khóa khi thẻ đang hoạt động, thì không đổi trạng thái và trả kết quả thành công nhất quán (idempotent), không tạo lỗi.
- Mỗi lần khóa/mở khóa ghi nhật ký gồm thời điểm, khách hàng, thẻ và kênh (app mobile).
- Khách hàng nhận thông báo xác nhận sau mỗi lần khóa/mở khóa thành công (theo giả định 9, nếu được xác nhận).