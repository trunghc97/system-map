# Sự cố
Khách gọi lên: thẻ tín dụng quẹt bị từ chối, máy POS hiện mã CARD-423. Nguyên nhân có thể là gì, xử lý ở service nào?

# Trả lời
## Kết luận nhanh

`CARD-423` (`declineReason=CARD_TEMP_LOCKED`) = **thẻ đang ở trạng thái khóa tạm thời do chính khách hàng tự khóa trên app** (`lockState = TEMP_LOCKED_CUSTOMER`, `lockSource = CUSTOMER_APP`). Không phải gian lận, không phải hạn mức, cũng không phải lỗi kỹ thuật.

## Service trả mã / nơi xử lý

- **Trả mã**: `cards/card-authorization` (`POST /card-authorization/initiate`) — bước (2) kiểm tra khóa **trước** hạn mức và gian lận.
- **Nguồn sự thật trạng thái khóa**: `cards/credit-card` (`GET /internal/v1/cards/{cardId}/lock-state`, không cache, timeout cứng 120 ms). `card-authorization` gọi service này (đã xác nhận theo system-map: `card-authorization` → `credit-card-api`).
- Chỉ đúng `TEMP_LOCKED_CUSTOMER` mới trả `CARD-423`; khi đó **không** gọi `limit-service`, **không** gọi `risk/fraud-evaluation`, **không** giữ hạn mức (`amountHeld=0`), **không** ghi giao dịch.

## Hướng xử lý cho khách

1. Khách **tự mở khóa trên app**: `POST /v1/cards/{cardId}/unlock-challenge` → OTP (purpose `CARD_TEMP_UNLOCK`) → `POST /v1/cards/{cardId}/temporary-unlock` (BFF `channels/retail-bff`) → `credit-card` chuyển `TEMP_LOCKED_CUSTOMER → NONE`, audit `action=UNLOCK`, báo thành công sau khi commit → quẹt lại được ngay.
2. Không dùng được app: tra `card_lock_audit` của `credit-card` (`locked_at`, `locked_by`, `lock_channel=CUSTOMER_APP`) để xác nhận thời điểm khóa; nếu khách khẳng định chưa từng khóa → chuyển **cards-team** kiểm tra bất thường (nghi lộ phiên/hành vi không phải chủ thẻ).

## Điểm dễ nhầm (loại trừ)

- `51 INSUFFICIENT_LIMIT` = vượt hạn mức; `59 FRAUD_SUSPECTED` = gian lận / luật dự phòng; `96 LOCK_STATE_UNAVAILABLE` = `credit-card` lỗi/timeout >120 ms → **không bao giờ là `CARD-423`**.
- Thẻ khóa bởi nguồn khác (`PERM_LOCKED_BANK` / `LOCKED_RISK` / `LOCKED_LEGAL`) cũng **không** trả `CARD-423`; và không mở khóa được trên app (`409 CARD-409-LOCK-NOT-SELF`).
- Giao dịch hoàn tiền/ghi có (`REFUND`/`CREDIT`) trên thẻ đang khóa vẫn được ghi nhận (bỏ qua kiểm tra khóa); giao dịch đã cấp phép trước thời điểm khóa không bị từ chối lại `CARD-423`.
- `CARD-423` là mã nghiệp vụ nội bộ, không phải mã ISO 8583 (ánh xạ ở tầng chuyển mạch); app không hiển thị mã `CARD-*` cho khách.

## Theo dõi nếu số ca tăng bất thường

- `card-authorization`: tỉ lệ `CARD-423`, thời gian `step=lock-state`, tỉ lệ `96` + `LOCK_STATE_UNAVAILABLE` (dấu hiệu `credit-card` chậm/timeout 120 ms).
- `credit-card`: lỗi và p99 của `GET /internal/v1/cards/{cardId}/lock-state` (SLO p99 ≤ 100 ms), `CARD-409-STATE-CONFLICT`, tồn đọng outbox/dead-letter thông báo khóa.


Nguồn: docs/van-hanh-khoa-tam-thoi-the-tin-dung.md (team cards) — mục 1, 2, 3, 4, 5, 8.2, 8.3, 9, 10 — https://git.example.local/cards/knowledge/blob/main/docs/van-hanh-khoa-tam-thoi-the-tin-dung.md, system-map get_dependencies cards/card-authorization (uses: cards/credit-card via credit-card-api, cards/limit-service, risk/fraud-evaluation), system-map get_repo cards/credit-card (owner cards-team, provides credit-card-api), system-map get_system_overview (domain operations-and-execution, system cards)
