# Quy ước của lớp BFF

## Mã lỗi
BFF chuyển nguyên mã lỗi nghiệp vụ của service phía sau cho app, không đổi sang mã khác.

## Quyền sở hữu
Trước khi gọi service phía sau, BFF kiểm tra thẻ hoặc tài khoản thuộc về khách đang đăng nhập. Không đúng chủ thì trả `CH-403` và không gọi tiếp.
