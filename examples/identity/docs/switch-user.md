# Chuyển đổi người dùng

## Điều kiện
Người dùng phải thuộc cùng một doanh nghiệp và có ít nhất hai vai trò. Phiên hiện tại phải đã xác thực OTP trong 15 phút gần nhất.

## Luồng xử lý
Ứng dụng gọi `POST /sessions/switch` của auth-api. Service kiểm tra vai trò qua user-profile, hủy phiên cũ rồi cấp phiên mới.

## Lỗi thường gặp
Mã `AUTH-409` nghĩa là phiên đang có lệnh chờ duyệt, phải hoàn tất hoặc hủy lệnh trước khi chuyển.
