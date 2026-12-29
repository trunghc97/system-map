# Cấp phép giao dịch thẻ

## Luồng xử lý
card-authorization kiểm tra trạng thái thẻ, hạn mức và điểm gian lận. Tổng thời gian không quá 800 ms; fraud-evaluation quá 200 ms thì dùng luật dự phòng.

## Mã phản hồi
`51` là không đủ hạn mức, `59` là nghi ngờ gian lận.
