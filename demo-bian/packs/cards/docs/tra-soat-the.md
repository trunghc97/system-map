# Tra soát giao dịch thẻ

## Nơi tiếp nhận
Mọi yêu cầu tra soát giao dịch thẻ do cards/card-case giữ hồ sơ, dù khách gửi từ kênh nào.

## Điều kiện tiếp nhận
- Chỉ nhận giao dịch đã hạch toán. Giao dịch còn chờ hạch toán trả `CASE-425`.
- Thời hạn là 60 ngày kể từ ngày lập sao kê có giao dịch đó, tính cả ngày thứ 60. Quá hạn trả `CASE-410`.
- Mỗi giao dịch chỉ có một hồ sơ đang mở. Gửi trùng trả `CASE-409` kèm mã hồ sơ đang có.

## Trạng thái hồ sơ
`TIEP_NHAN`, `DANG_XU_LY`, `CHAP_THUAN`, `TU_CHOI`. Hai trạng thái đầu là đang mở.

## Nghi gian lận
Lý do `KHONG_NHAN_RA_GIAO_DICH` thì hồ sơ phải gắn cờ `nghiGianLan = true` để team rủi ro lọc ra xử lý.
