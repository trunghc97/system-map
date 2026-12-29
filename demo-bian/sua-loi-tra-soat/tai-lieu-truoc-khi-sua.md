# Tra soát giao dịch thẻ tín dụng trên app mobile

Khách cá nhân gửi yêu cầu tra soát một giao dịch thẻ và xem trạng thái hồ sơ ngay trên app. Khoản đang tra soát không tính vào số tiền thanh toán tối thiểu. Tài liệu này mô tả những gì có trong diff và thiết kế. Mục "Chưa chốt" liệt kê chỗ còn hở.

## Luồng

1. `retail-mobile-app` gọi `retail-bff` (`POST` hoặc `GET /cards/{cardId}/disputes`).
2. `retail-bff` kiểm tra thẻ thuộc khách đang đăng nhập. Sai chủ thì trả `CH-403` (HTTP 403) và không gọi tiếp.
3. `retail-bff` proxy sang `card-case-api` và trả nguyên HTTP status và body, kể cả mã `CASE-*`.
4. `card-case` giữ hồ sơ, bất kể kênh gửi. Khi tạo hồ sơ nó gọi:
   - `credit-card-api` để lấy giao dịch và số tiền.
   - `card-clearing-api` để lấy trạng thái hạch toán và ngày lập sao kê.
5. Khi đổi trạng thái hồ sơ, `card-case` gọi `notification-hub-api` (template `CARD_CASE_STATUS`, kèm `cardId`, `caseId`, `status`).
6. `card-billing` gọi `GET /card-cases/open-transactions` để lấy các khoản đang tra soát, rồi tính số tiền tối thiểu.

## Service và API

### cards/card-case (card-case-api v1.1.0)

**POST `/card-cases`**
- Request: `{ cardId, transactionId, reasonCode, channel }`. `channel` chỉ nhận `MOBILE`.
- 201: `{ caseId, cardId, transactionId, reasonCode, status: "TIEP_NHAN", nghiGianLan, createdAt }`.
- `nghiGianLan = true` khi và chỉ khi `reasonCode == KHONG_NHAN_RA_GIAO_DICH`. Các lý do khác thì `false`.
- Thứ tự kiểm tra: đầu vào, giao dịch tồn tại, đã hạch toán, hạn 60 ngày, trùng hồ sơ mở.

**GET `/card-cases?cardId=`**
- 200: `{ items: [{ caseId, transactionId, submittedAt, status }] }`, sắp theo thời điểm tạo.
- `submittedAt` lấy từ `createdAt`.

**GET `/card-cases/open-transactions?cardId=&statementDate=`** (nội bộ, cho billing)
- 200: `{ items: [{ transactionId, amount, caseId }] }`. Chỉ trả hồ sơ `TIEP_NHAN` và `DANG_XU_LY`.
- Code hiện tại đọc `cardId` và bỏ qua `statementDate`.

### cards/card-billing
- `MinimumPaymentCalculator.calculate(cardId, statementDate, statementBalance)`:
  - `excluded` = tổng `amount` của các giao dịch có hồ sơ mở.
  - `base = max(0, dưNợ − excluded)`.
  - `min = min(base, max(base × 5 / 100, 100000))`. Phép chia nguyên, làm tròn xuống đồng.
  - Trả `minimumPayment` và `excludedDisputedAmount`.
- Chỉ dùng cho sao kê chưa chốt. Sao kê đã lập thì không tính lại.
- Contract `retrieve` có thêm trường tuỳ chọn `excludedDisputedAmount` (int64).
- Ví dụ: dư nợ 10.000.000, tra soát 4.000.000 → min 300.000. Dư nợ 3.000.000, tra soát 2.000.000 → base 1.000.000, 5% = 50.000, nên min = 100.000. Dư nợ 3.000.000, tra soát 2.950.000 → base 50.000, nên min = 50.000. Toàn bộ đang tra soát → min = 0.

### channels/retail-bff
- `POST /cards/{cardId}/disputes`, body `{ transactionId, reasonCode }`. Proxy sang `POST /card-cases` với `channel = MOBILE`.
- `GET /cards/{cardId}/disputes`. Proxy sang `GET /card-cases?cardId=`.
- Response mô tả: 201, 403 (`CH-403`), 409 (`CASE-409`), 422 (`CASE-425`, `CASE-410`).

### channels/retail-mobile-app
- Màn hình gửi: chọn giao dịch và lý do. Thành công thì hiện `caseId`.
- Màn hình danh sách: mã hồ sơ, giao dịch, ngày gửi, nhãn trạng thái.
- Nhãn trạng thái: `TIEP_NHAN` = Tiếp nhận, `DANG_XU_LY` = Đang xử lý, `CHAP_THUAN` = Chấp thuận, `TU_CHOI` = Từ chối.

## Quy tắc

- Chỉ nhận giao dịch đã hạch toán và có ngày lập sao kê.
- Hạn là 60 ngày kể từ ngày lập sao kê. Ngày thứ 60 vẫn nhận, từ ngày 61 bị từ chối. Tính theo ngày lịch, múi giờ `Asia/Ho_Chi_Minh`.
  - Ví dụ: sao kê 2026-10-01 thì ngày thứ 60 là 2026-11-30. 23:59 ngày 30/11 giờ VN được nhận. 17:30 UTC ngày 30/11 (đã là 01/12 giờ VN) bị `CASE-410`.
- Mỗi giao dịch chỉ có một hồ sơ mở (`TIEP_NHAN` hoặc `DANG_XU_LY`).
- Hồ sơ cũ `CHAP_THUAN` hoặc `TU_CHOI` không tính là mở. Hiện cho gửi lại và tạo hồ sơ mới (giả định, chưa xác nhận).
- Hồ sơ `TU_CHOI` không còn trong `open-transactions`, nên khoản được tính lại từ kỳ sao kê sau.
- Đổi sang cùng trạng thái hiện có thì không làm gì và không gửi thông báo.
- Khách chỉ xem được hồ sơ của thẻ mình sở hữu, kiểm tra ở `retail-bff`.

## Mã lỗi

| Mã | HTTP | Nơi trả | Khi nào | Ghi chú |
|---|---|---|---|---|
| `CASE-425` | 422 | card-case | Giao dịch chưa hạch toán, hoặc không có thông tin hạch toán, hoặc thiếu ngày lập sao kê | Không tạo hồ sơ |
| `CASE-410` | 422 | card-case | Quá 60 ngày kể từ ngày lập sao kê | Không tạo hồ sơ |
| `CASE-409` | 409 | card-case | Giao dịch đã có hồ sơ `TIEP_NHAN` hoặc `DANG_XU_LY` | Body có `existingCaseId`. App hiển thị mã này |
| `CH-403` | 403 | retail-bff | Thẻ không thuộc khách đang đăng nhập | Body `{"code":"CH-403"}`. Không gọi card-case |
| `CASE-400` | 400 | card-case | Thiếu `cardId`, `transactionId`, `reasonCode`, hoặc `channel` khác `MOBILE`. Với GET là thiếu `cardId` | Có trong code, không có trong thiết kế |
| `CASE-404` | 404 | card-case | Không tìm thấy giao dịch hoặc hồ sơ | Có trong code, không có trong thiết kế |
| `CASE-502` | 502 | card-case | Lỗi gọi `credit-card-api`, `card-clearing-api` hoặc `notification-hub-api` | Có trong code, không có trong thiết kế |

Body lỗi của card-case: `{ code, message, existingCaseId? }`. App chỉ có thông báo riêng cho `CASE-425`, `CASE-410`, `CASE-409`, `CH-403`. Mã khác hiện câu chung "Có lỗi xảy ra, vui lòng thử lại."

## Chưa chốt, lưu ý khi tra cứu

- **`CHAP_THUAN` và số tiền tối thiểu:** thiết kế (giả định 5) nói khoản `CHAP_THUAN` tiếp tục bị loại. Code chỉ loại hồ sơ đang mở, nên khoản `CHAP_THUAN` hiện **được tính lại** vào số tiền tối thiểu. Cần xác nhận hành vi đúng.
- **Chưa thấy trong diff:** `card-billing` mới có `DisputedTransactionClient` là interface. Chưa thấy bản cài đặt gọi HTTP, và chưa thấy chỗ nối vào luồng tính sao kê. Lỗi khi gọi card-case chưa được xử lý.
- **Chưa thấy trong diff:** `card-case` chưa có endpoint đổi trạng thái. `changeStatus` chỉ là hàm service, nên chưa rõ nguồn nào chuyển `DANG_XU_LY`, `CHAP_THUAN`, `TU_CHOI`.
- **Lưu trữ:** repository hiện là in-memory, mất dữ liệu khi khởi động lại.
- **Đường dẫn downstream chưa có hợp đồng:** `/cards/{id}/transactions/{id}` (credit-card), `/card-clearing/transactions/{id}` (clearing, `postingStatus = HACH_TOAN`), `/notifications` (notification-hub). Các đường dẫn này do code tự giả định.
- **Chưa chốt:** danh sách lý do đầy đủ (`reasonCode` hiện không được kiểm tra giá trị), huỷ hồ sơ, đính kèm tài liệu, xử lý khoản tiền khi `CHAP_THUAN`, nội dung và kênh thông báo.
- Mỗi yêu cầu chỉ một giao dịch.
- Sao kê đã lập giữ nguyên (giả định 6, cần xác nhận).
