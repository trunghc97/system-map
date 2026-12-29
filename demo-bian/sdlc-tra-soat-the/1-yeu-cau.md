# Tra soát giao dịch thẻ tín dụng trên app mobile

## Mục tiêu
Khách hàng cá nhân gửi yêu cầu tra soát một giao dịch thẻ tín dụng ngay trên app mobile và theo dõi tình trạng xử lý hồ sơ. Khoản đang tra soát không bị tính vào số tiền thanh toán tối thiểu của kỳ sao kê.

## Quy tắc đã có trong tài liệu (team cards)
- Hồ sơ tra soát do `cards/card-case` giữ, dù khách gửi từ kênh nào (`docs/tra-soat-the.md`).
- Chỉ nhận giao dịch đã hạch toán. Giao dịch chờ hạch toán trả `CASE-425`.
- Thời hạn là 60 ngày kể từ ngày lập sao kê có giao dịch đó, tính cả ngày thứ 60. Quá hạn trả `CASE-410`.
- Mỗi giao dịch chỉ có một hồ sơ đang mở. Gửi trùng trả `CASE-409` kèm mã hồ sơ đang có.
- Trạng thái hồ sơ: `TIEP_NHAN`, `DANG_XU_LY`, `CHAP_THUAN`, `TU_CHOI`. Hai trạng thái đầu là đang mở.
- Lý do `KHONG_NHAN_RA_GIAO_DICH` thì hồ sơ gắn cờ `nghiGianLan = true`.
- Sao kê (`docs/sao-ke-the.md`): trừ các giao dịch có hồ sơ đang mở khỏi dư nợ sao kê trước khi tính số tiền tối thiểu. Hồ sơ bị từ chối thì khoản đó được tính lại từ kỳ sao kê sau.
- Số tiền tối thiểu là 5% dư nợ sao kê, không thấp hơn 100.000 đồng, không vượt quá dư nợ sao kê.

## Phạm vi
- Khách gửi yêu cầu tra soát một giao dịch thẻ từ app mobile.
- Khách xem danh sách hồ sơ và trạng thái xử lý của từng hồ sơ.
- Khoản đang tra soát được loại khỏi cách tính số tiền thanh toán tối thiểu.

## Giả định (cần xác nhận)
1. Mỗi yêu cầu gửi một giao dịch. Gửi nhiều giao dịch cùng lúc nằm ngoài phạm vi.
2. Khách chọn lý do từ danh sách có sẵn. Danh sách lý do ngoài `KHONG_NHAN_RA_GIAO_DICH` chưa có trong tài liệu.
3. Khách chỉ xem được hồ sơ của thẻ mình sở hữu.
4. Khi hồ sơ đổi trạng thái, khách nhận thông báo. Tài liệu chưa nêu nội dung và kênh thông báo.
5. Khi hồ sơ `CHAP_THUAN`, khoản đó tiếp tục không tính vào số tiền tối thiểu. Tài liệu chỉ nói rõ trường hợp `TU_CHOI`.
6. Hồ sơ mở giữa kỳ thì ảnh hưởng đến sao kê chưa chốt. Sao kê đã lập thì giữ nguyên. Cần xác nhận.
7. "Ngày thứ 60" tính theo ngày lịch, múi giờ Việt Nam.

## Câu hỏi còn mở
- Danh sách lý do tra soát đầy đủ?
- Khách có được huỷ hồ sơ đang mở không?
- Khách có được đính kèm tài liệu hoặc ghi chú không?
- Khi hồ sơ `CHAP_THUAN`, khoản tiền được xử lý ra sao (hoàn, ghi có) và hiển thị thế nào trên app?

## Tiêu chí chấp nhận
- Cho giao dịch thẻ đã hạch toán, trong 60 ngày kể từ ngày lập sao kê, chưa có hồ sơ mở: khi khách gửi yêu cầu trên app thì hồ sơ được tạo ở trạng thái `TIEP_NHAN` và app hiển thị mã hồ sơ.
- Cho giao dịch còn chờ hạch toán: khi khách gửi yêu cầu thì bị từ chối với mã `CASE-425` và không tạo hồ sơ.
- Cho giao dịch đúng ngày thứ 60 kể từ ngày lập sao kê: yêu cầu được chấp nhận. Từ ngày thứ 61 thì bị từ chối với mã `CASE-410`.
- Cho giao dịch đã có hồ sơ ở `TIEP_NHAN` hoặc `DANG_XU_LY`: khi khách gửi lại thì bị từ chối với `CASE-409` và app hiển thị mã hồ sơ đang có.
- Cho giao dịch có hồ sơ cũ ở `CHAP_THUAN` hoặc `TU_CHOI`: hành vi gửi lại cần được xác nhận theo giả định. Hồ sơ cũ không được tính là hồ sơ đang mở.
- Khi lý do là `KHONG_NHAN_RA_GIAO_DICH` thì hồ sơ có `nghiGianLan = true`. Với các lý do khác thì cờ này là false.
- Yêu cầu gửi từ app mobile được `card-case` giữ hồ sơ và có thể tra cứu giống hồ sơ từ kênh khác.
- Khách xem được danh sách hồ sơ tra soát của mình với mã hồ sơ, giao dịch, ngày gửi và trạng thái hiện tại thuộc một trong `TIEP_NHAN`, `DANG_XU_LY`, `CHAP_THUAN`, `TU_CHOI`.
- Khi trạng thái hồ sơ đổi, app hiển thị trạng thái mới ở lần xem kế tiếp và khách nhận thông báo (nội dung theo giả định 4).
- Khách không xem được hồ sơ của thẻ hoặc khách hàng khác.
- Cho kỳ sao kê có giao dịch thuộc hồ sơ mở: dư nợ dùng để tính số tiền tối thiểu đã trừ các giao dịch đó. Ví dụ dư nợ 10.000.000 đồng, trong đó 4.000.000 đồng đang tra soát, thì số tiền tối thiểu = 5% × 6.000.000 = 300.000 đồng.
- Cho dư nợ sau khi trừ khoản tra soát mà 5% thấp hơn 100.000 đồng: số tiền tối thiểu là 100.000 đồng. Nếu dư nợ sau khi trừ thấp hơn 100.000 đồng thì số tiền tối thiểu bằng đúng dư nợ đó.
- Cho kỳ sao kê mà mọi giao dịch đang tra soát: số tiền tối thiểu không vượt quá dư nợ sau khi trừ và không âm.
- Khi hồ sơ chuyển sang `TU_CHOI`: khoản đó được tính lại vào dư nợ sao kê từ kỳ sao kê sau, và kỳ đã lập không bị tính lại.
- Cho giao dịch không có hồ sơ mở: giao dịch vẫn được tính vào số tiền tối thiểu như bình thường.