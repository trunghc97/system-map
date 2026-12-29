# Chuyển tiền trong nước

## Luồng xử lý
Kênh gọi `POST /payment-order/initiate`. payment-order kiểm tra hạn mức ở payments/limit-service, xin điểm gian lận ở fraud-evaluation, rồi giao cho payment-execution. Lệnh nội bộ hạch toán ngay ở position-keeping, lệnh liên ngân hàng đi qua ach-operations.

## Mã lỗi
- `PAY-409`: trùng mã yêu cầu trong 24 giờ. Kênh phải tra trạng thái lệnh cũ, không gửi lại.
- `PAY-422`: vượt hạn mức ngày.
- `PAY-504`: chuyển mạch không trả lời. Lệnh ở trạng thái chờ đối soát, chưa được hoàn tiền.
