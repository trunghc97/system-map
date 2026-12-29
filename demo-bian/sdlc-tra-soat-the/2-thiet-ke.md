## Thiết kế: tra soát giao dịch thẻ trên app mobile

**Luồng:** retail-mobile-app → retail-bff (kiểm tra chủ thẻ, lỗi `CH-403`) → card-case (giữ hồ sơ). card-billing hỏi card-case danh sách giao dịch đang tra soát khi tính số tiền tối thiểu.

### 1. card-case-api (cards/card-case)
**POST `/card-cases`**
- Request: `{ "cardId": string, "transactionId": string, "reasonCode": string, "channel": "MOBILE" }`
- 201: `{ "caseId", "cardId", "transactionId", "reasonCode", "status": "TIEP_NHAN", "nghiGianLan": bool, "createdAt" }`
- `nghiGianLan = true` khi và chỉ khi `reasonCode == KHONG_NHAN_RA_GIAO_DICH`.
- Lỗi nghiệp vụ:
  - `CASE-425` (HTTP 422): giao dịch chưa hạch toán.
  - `CASE-410` (HTTP 422): quá 60 ngày kể từ ngày lập sao kê. Ngày thứ 60 vẫn được nhận, tính theo ngày lịch giờ Việt Nam.
  - `CASE-409` (HTTP 409): đã có hồ sơ `TIEP_NHAN` hoặc `DANG_XU_LY`. Body có `existingCaseId`.
- Hồ sơ cũ `CHAP_THUAN` hoặc `TU_CHOI` không tính là hồ sơ mở. Tạm cho gửi lại (giả định, cần xác nhận).

**GET `/card-cases?cardId=...`**
- 200: `{ "items": [{ "caseId", "transactionId", "submittedAt", "status" }] }`
- `status` thuộc `TIEP_NHAN | DANG_XU_LY | CHAP_THUAN | TU_CHOI`.

**GET `/card-cases/open-transactions?cardId=...&statementDate=...`** (API nội bộ cho billing)
- 200: `{ "items": [{ "transactionId", "amount", "caseId" }] }`
- Chỉ trả hồ sơ đang mở.

**Đổi trạng thái hồ sơ:** gọi notification-hub gửi thông báo cho khách. Nội dung theo giả định 4.

### 2. card-billing-api (cards/card-billing)
- Khi tính số tiền tối thiểu của sao kê chưa chốt: `base = dưNợSaoKê − tổng(giao dịch có hồ sơ mở)`.
- `min = min(base, max(5% × base, 100000))`, và `min >= 0`.
- Sao kê đã lập thì giữ nguyên.
- Hồ sơ `TU_CHOI`: khoản được tính lại từ kỳ sao kê sau.
- Hồ sơ `CHAP_THUAN`: tiếp tục loại khỏi số tiền tối thiểu (giả định 5).
- Contract API hiện có giữ nguyên. Có thể thêm trường tuỳ chọn `excludedDisputedAmount` ở response để hiển thị.

### 3. retail-bff-api (channels/retail-bff)
- **POST `/cards/{cardId}/disputes`**: body `{ transactionId, reasonCode }`, proxy sang `POST /card-cases`.
- **GET `/cards/{cardId}/disputes`**: proxy sang `GET /card-cases?cardId=`.
- Kiểm tra thẻ thuộc khách đang đăng nhập trước khi gọi tiếp. Sai chủ thì trả `CH-403`.
- Chuyển nguyên mã lỗi `CASE-4xx` cho app, không đổi mã.

### 4. retail-mobile-app
- Màn hình gửi tra soát: chọn giao dịch và lý do.
- Thành công thì hiển thị `caseId`.
- `CASE-409` thì hiển thị `existingCaseId`.
- Hiển thị thông báo lỗi riêng cho `CASE-425` và `CASE-410`.
- Màn hình danh sách hồ sơ gồm mã hồ sơ, giao dịch, ngày gửi và trạng thái.

### Còn mở
Danh sách lý do đầy đủ, huỷ hồ sơ, đính kèm tài liệu, xử lý khoản tiền khi `CHAP_THUAN`.

## Repo cần sửa
- cards/card-case: Thêm POST /card-cases (kiểm tra CASE-425/410/409, nghiGianLan, trạng thái TIEP_NHAN), GET /card-cases?cardId=, GET /card-cases/open-transactions cho billing. Gọi credit-card-api và card-clearing-api để lấy giao dịch, trạng thái hạch toán và ngày sao kê. Gọi notification-hub khi đổi trạng thái.
- cards/card-billing: Gọi card-case open-transactions, trừ khoản đang tra soát khỏi dư nợ trước khi tính số tiền tối thiểu (5%, sàn 100.000, không vượt dư nợ, không âm). Không tính lại sao kê đã lập; khoản TU_CHOI tính lại từ kỳ sau.
- channels/retail-bff: Thêm POST và GET /cards/{cardId}/disputes, proxy sang card-case-api, kiểm tra chủ thẻ (CH-403), chuyển nguyên mã lỗi CASE-*.
- channels/retail-mobile-app: Làm màn hình gửi yêu cầu tra soát và màn hình danh sách hồ sơ, trạng thái, xử lý các mã lỗi CASE-425/410/409.

## Đã xét, không sửa
- cards/card-collections: Gọi card-billing-api nhưng contract hiện có không đổi. Chỉ đổi giá trị số tiền tối thiểu, nên không phải sửa code.
- cards/credit-card: card-case chỉ đọc qua credit-card-api, API không đổi.
- cards/card-clearing: card-case chỉ đọc trạng thái hạch toán, API không đổi.
- channels/notification-hub: Dùng API gửi thông báo hiện có. Nội dung thông báo là dữ liệu truyền vào.