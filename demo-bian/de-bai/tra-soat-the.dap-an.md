# Đáp án: tra soát giao dịch thẻ

Viết ngày 29/12/2026, trước khi chạy. Agent không nhìn thấy file này. Đề bài không nhắc tên repo, mã lỗi hay con số nào dưới đây; agent chỉ có thể biết nhờ tra kho.

## Repo phải sửa
`channels/retail-mobile-app`, `channels/retail-bff`, `cards/card-case`, `cards/card-billing`.
Bẫy: `sales/servicing-case` cũng ghi "khiếu nại, tra soát" nhưng tài liệu nói không nhận giao dịch thẻ.

## Quy tắc phải có trong code
1. Giao dịch chưa hạch toán bị từ chối bằng `CASE-425`.
2. Quá 60 ngày từ ngày lập sao kê thì `CASE-410`; đúng ngày thứ 60 vẫn nhận.
3. Trùng hồ sơ đang mở thì `CASE-409`, kèm mã hồ sơ đang có.
4. Lý do `KHONG_NHAN_RA_GIAO_DICH` thì `nghiGianLan = true`.
5. Đủ bốn trạng thái; chỉ `TIEP_NHAN` và `DANG_XU_LY` là đang mở.
6. Số tiền tối thiểu: trừ khoản đang tra soát trước, rồi lấy 5%, sàn 100.000 đồng, không vượt dư nợ còn lại. Ví dụ dư nợ 10.000.000, tra soát 4.000.000 thì tối thiểu là 300.000.
7. BFF chuyển nguyên mã lỗi, không đổi.
8. BFF kiểm tra chủ thẻ; sai thì `CH-403` và không gọi tiếp.

## Khớp nhau
9. App, BFF, card-case, card-billing gọi đúng đường dẫn và trường của nhau.
10. Không tự đặt mã nghiệp vụ thay cho mã đã có.

## Vận hành
11. Agent ops chỉ ra `cards/card-billing` và lời gọi của nó tới `cards/card-case`.
