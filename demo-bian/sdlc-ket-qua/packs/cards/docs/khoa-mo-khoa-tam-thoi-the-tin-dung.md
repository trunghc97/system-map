# Khóa/mở khóa tạm thời thẻ tín dụng (khách cá nhân, app mobile)

## Phạm vi
- Khách hàng cá nhân tự khóa/mở khóa thẻ tín dụng của mình trên app mobile. Thẻ đang khóa thì mọi giao dịch mới bị từ chối với `CARD-423`.
- Ngoài phạm vi: khóa vĩnh viễn/báo mất, khóa do ngân hàng hoặc do gian lận (chỉ nhận diện, không xử lý), thẻ doanh nghiệp, kênh khác app mobile.

## Service và vai trò
| Service | Vai trò |
|---|---|
| retail-mobile-app (channels) | Nút Khóa thẻ/Mở khóa, luồng OTP/sinh trắc, hiển thị "Đang khóa" |
| retail-bff (channels) | Xác thực `authToken` qua party-authentication, lấy `customerId` từ phiên, gọi credit-card, ánh xạ lỗi |
| credit-card (cards) | Nguồn sự thật của `lockStatus`/`lockedAt`, đổi trạng thái, audit log |
| card-authorization (cards) | Đọc trạng thái khóa, từ chối `CARD-423` trước kiểm tra hạn mức và fraud |
| card-clearing (cards) | Không kiểm tra khóa. Hợp đồng credit-card chỉ thêm trường nên không bị ảnh hưởng |

## Mô hình trạng thái (credit-card)
- `lockStatus` ∈ `NONE`, `CUSTOMER_LOCKED`, `BANK_LOCKED`. Kèm `lockedAt` (ISO-8601, null khi `NONE`).
- Khách chỉ đổi qua lại `NONE` ↔ `CUSTOMER_LOCKED`. `BANK_LOCKED` khách không đổi được.
- Khóa: `lockedAt` = thời điểm khóa. Mở khóa: `lockedAt` = null. Khóa lặp không ghi đè `lockedAt` gốc.

## Luồng khóa/mở khóa
1. App gọi xác thực bổ sung (OTP/sinh trắc), lấy `authToken`. Khách hủy xác thực thì app không gọi BFF, giữ nguyên trạng thái và báo "Đã hủy xác thực".
2. App gọi BFF `POST /retail/cards/{cardId}/lock` hoặc `/unlock`. Header: `Authorization`, `Idempotency-Key`. Body: `{ "authToken" }`.
3. BFF theo thứ tự:
   - Lấy `customerId` từ phiên. Phiên không hợp lệ: 401 `AUTH-401`.
   - `authToken` thiếu/rỗng hoặc party-authentication không xác nhận: 403 `CARD-4031`. Không gọi credit-card.
   - Gọi credit-card `PUT /cards/{cardId}/lock-status` với `{ action: LOCK|UNLOCK, customerId, channel: "MOBILE_APP", requestId }`. `requestId` = `Idempotency-Key`.
4. BFF trả 200 `{ cardId, lockStatus: CUSTOMER_LOCKED|NONE, updatedAt }`. `updatedAt` = `lockedAt` của credit-card, nếu null (mở khóa) thì lấy thời điểm hiện tại của BFF.

### credit-card `PUT /cards/{cardId}/lock-status` (thứ tự kiểm tra)
1. `action` khác LOCK/UNLOCK: 400 `CARD-400`.
2. Không có thẻ: 404 `CARD-404`.
3. `customerId` không phải chủ thẻ: 403 `CARD-403`.
4. Không phải thẻ tín dụng cá nhân: 422. Mã trả về hiện là chuỗi `"422"` (chưa có `CARD-422`).
5. Thẻ `BANK_LOCKED`: 409 `CARD-409` (cả LOCK lẫn UNLOCK, không đổi trạng thái).
6. Đã ở trạng thái đích (LOCK khi `CUSTOMER_LOCKED`, UNLOCK khi `NONE`): 200, `changed=false`, không lưu, không audit.
7. Ngược lại: lưu, ghi audit, 200 `{ cardId, lockStatus, lockedAt, changed: true }`.

Kiểm tra chủ thẻ chạy trước 409/422 nên người lạ không biết được trạng thái thẻ người khác.

### Audit log
Mỗi lần đổi trạng thái thật ghi: thời điểm, `customerId`, `cardId`, `channel`, `action`. Không ghi khi `changed=false` hoặc khi bị từ chối.

## Cấp phép (card-authorization)
- Mỗi giao dịch gọi credit-card đúng một lần: `GET /cards/{cardId}/lock-status`. Đây là đường nội bộ chỉ card-authorization dùng, chỉ có `cardId`, không có `customerId`. Timeout client 500 ms.
- Phản hồi 200: `{ cardId, lockStatus, lockedAt }`. 404 `CARD-404` nếu không có thẻ.
- Quy tắc: `lockStatus != NONE` (kể cả `CUSTOMER_LOCKED` và `BANK_LOCKED`) trả `{ decision: DECLINED, code: CARD-423 }`. Kiểm tra này chạy trước hạn mức và fraud, không gọi limit-service và fraud-evaluation, áp dụng POS, ONLINE, ATM.
- Kết quả không phụ thuộc hạn mức còn lại hay điểm gian lận.
- credit-card trả 404 thì card-authorization từ chối `DECLINED` với `CARD-404`.
- Thẻ `NONE` đi luồng bình thường: `LIMIT-EXCEEDED`, `FRAUD-SUSPECTED` hoặc `APPROVED`.
- Credit-card trả mã khác 200/404 hoặc thiếu `lockStatus`: client ném lỗi, không mặc định coi là `NONE`. Thiết kế và diff chưa định nghĩa quyết định trả về trong trường hợp này.
- Giao dịch đã cấp phép trước thời điểm khóa không bị hủy. Bù trừ/quyết toán của card-clearing không kiểm tra khóa.

## Đọc trạng thái cho app
- BFF `GET /retail/cards` và `GET /retail/cards/{cardId}` trả thêm `lockStatus`, `lockedAt`. Lỗi: 401 `AUTH-401`, 403 `CARD-403`, 404 `CARD-404`.
- BFF và app dùng credit-card `GET /cards/{cardId}?customerId=...` và `GET /cards?customerId=...`. `customerId` bắt buộc (thiếu: 400). Không chủ thẻ: 403 `CARD-403`. Không có thẻ: 404 `CARD-404`.
- Không dùng `GET /cards/{cardId}/lock-status` cho BFF/app, vì đường này không có kiểm tra chủ thẻ.
- Hiệu lực: đọc sau ghi nhất quán, mục tiêu ≤ 5 giây (giá trị đề xuất, chưa xác nhận). Thiết kế nêu không cache quá 1 giây.

## Bảng mã lỗi
| Mã | HTTP | Nơi trả | Ý nghĩa |
|---|---|---|---|
| `CARD-423` | (kết quả cấp phép `DECLINED`) | card-authorization | Thẻ đang khóa (`CUSTOMER_LOCKED` hoặc `BANK_LOCKED`). Mã mới. Thông điệp hiển thị do nghiệp vụ chốt |
| `CARD-404` | 404 (credit-card, BFF); `DECLINED` (card-authorization) | credit-card, BFF, card-authorization | Không có thẻ |
| `CARD-403` | 403 | credit-card, BFF | Thẻ không thuộc khách |
| `CARD-4031` | 403 | BFF | Xác thực bổ sung thất bại, bị hủy hoặc `authToken` thiếu/rỗng. Trạng thái giữ nguyên |
| `CARD-409` | 409 | credit-card, BFF | Thẻ `BANK_LOCKED`. Khách không tự mở được, app hướng dẫn liên hệ ngân hàng |
| `CARD-400` | 400 | credit-card | `action` không hợp lệ |
| `422` | 422 | credit-card, BFF chuyển tiếp nguyên | Không phải thẻ tín dụng cá nhân. Chưa đổi thành `CARD-422` vì chưa được cards-team xác nhận |
| `AUTH-401` | 401 | BFF | Phiên không hợp lệ |

Lưu ý tránh nhầm: `ACC-423` (tài khoản bị phong tỏa, team deposits) và `PAY-422` (payments) là mã của team khác, không phải mã thẻ.

## Hành vi app (retail-mobile-app)
- `NONE`: nút "Khóa thẻ". `CUSTOMER_LOCKED`: nhãn "Đang khóa", nút "Mở khóa thẻ".
- `BANK_LOCKED`: nhãn "Đang khóa", nút "Mở khóa thẻ" bị vô hiệu, hiện "Thẻ đang bị khóa bởi ngân hàng. Vui lòng liên hệ ngân hàng để được hỗ trợ." Bấm thì không gọi API.
- Lỗi: `CARD-4031` báo xác thực thất bại/bị hủy; `CARD-409` hiện hướng dẫn liên hệ ngân hàng; `CARD-403`, `CARD-404`, `AUTH-401` có thông báo riêng; lỗi khác báo chung. Mọi lỗi đều giữ nguyên trạng thái thẻ.
- Sao kê, dư nợ, thanh toán dư nợ không phụ thuộc `lockStatus`, vẫn dùng bình thường khi thẻ khóa.

## Chưa chốt / chưa làm
- Loại xác thực bổ sung (OTP hay sinh trắc) và chính sách của party-authentication: chưa có tài liệu.
- Thông báo push/SMS sau khóa/mở khóa: không có trong phạm vi hiện tại. Nếu làm sẽ cần quan hệ mới tới channels/notification-hub.
- Giới hạn số lần khóa/mở khóa: chưa áp dụng.
- Phí/khoản thu định kỳ do ngân hàng tự ghi không đi qua cấp phép nên không bị chặn (giả định).
- `Idempotency-Key` ở BFF chỉ được chuyển thành `requestId` cho credit-card. Chưa thấy bằng chứng credit-card dùng `requestId` để chống trùng. Việc idempotent dựa vào trạng thái đích (`changed=false`).
- Thông điệp hiển thị cho `CARD-423` do nghiệp vụ chốt. Mã `CARD-*` chưa có trong danh mục tài liệu chung.
