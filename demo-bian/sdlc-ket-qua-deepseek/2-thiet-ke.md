# Thiết kế: KH khóa/mở khóa tạm thời thẻ tín dụng trên app + từ chối giao dịch `CARD-423`

## 1. Repo & phạm vi (4 repo sửa, theo thứ tự sửa)

| # | Repo | Vai trò | Sửa gì |
|---|------|---------|--------|
| 1 | `cards/credit-card` | Nơi giữ trạng thái thẻ (nguồn sự thật) | Thêm mô hình khóa tạm thời + API đọc `lock-state` + API khóa/mở khóa + audit + gọi `notification-hub-api` + sửa tài liệu |
| 2 | `cards/card-authorization` | Cấp phép thời gian thực | Kiểm tra khóa trước khi cấp phép, trả `CARD-423`; ghi có/hoàn tiền bỏ qua kiểm tra khóa |
| 3 | `channels/retail-bff` | API cho mobile | Endpoint challenge + lock/unlock, lấy danh tính từ session, map lỗi; thêm `lockState` vào card detail/list |
| 4 | `channels/retail-mobile-app` | UI | Nút khóa/mở khóa, hiển thị trạng thái ở chi tiết + danh sách thẻ, luồng OTP, thông báo lỗi thân thiện |

Không sửa: `cards/card-clearing` (chỉ gọi `credit-card-api`, thay đổi là bổ sung – tương thích ngược, cần test hồi quy ghi có/hoàn tiền trên thẻ đang khóa), `channels/notification-hub`, `channels/party-authentication`, `risk/fraud-evaluation`, `cards/limit-service` (giữ nguyên hành vi/hợp đồng).
Quan hệ mới: `cards/credit-card` → `channels/notification-hub` (gửi thông báo khóa/mở khóa thành công).

## 2. Mô hình trạng thái trong `cards/credit-card`

Không ghi đè trạng thái vòng đời thẻ; thêm trục trạng thái khóa riêng (1 bản ghi/card, unique `card_id` → không sinh bản ghi trùng):

- `status` (giữ nguyên): `ACTIVE | BLOCKED | CLOSED`
- `lock_state`: `NONE | TEMP_LOCKED_CUSTOMER | PERM_LOCKED_BANK | LOCKED_RISK | LOCKED_LEGAL`
- `lock_source`: `CUSTOMER_APP | BANK_OPERATIONS | RISK | LEGAL | null`
- `locked_at`, `locked_by`, `lock_channel`
- `state_version` (tăng mỗi lần đổi trạng thái), `updated_at`
- Bảng audit `card_lock_audit(audit_id, card_id, customer_id, action=LOCK|UNLOCK, from_state, to_state, channel, actor, request_id, created_at)` — **chỉ ghi khi trạng thái thực sự đổi** (changed=true).
- Suy diễn: `authorization_blocked = lock_state != NONE`; `customer_unlockable = lock_state == TEMP_LOCKED_CUSTOMER`.

Ghi trạng thái là **transactional, commit trước khi trả 200** → không có khoảng trễ (TC 21).

## 3. Hợp đồng API `credit-card-api` (thay đổi chỉ bổ sung, không phá vỡ)

### 3.1 `GET /internal/v1/cards/{cardId}/lock-state` (dùng cho card-authorization)
200:
```json
{ "cardId": "CC-000123", "lockState": "TEMP_LOCKED_CUSTOMER",
  "lockSource": "CUSTOMER_APP", "authorizationBlocked": true,
  "customerUnlockable": true, "stateVersion": 43,
  "updatedAt": "2026-01-05T10:00:00Z" }
```
404 `CARD-404-NOT-FOUND`. SLO phản hồi p99 ≤ 100 ms. Bổ sung field vào response chi tiết/danh sách thẻ hiện có: `lockState`, `lockSource`, `customerUnlockable`, `lockedAt`.

### 3.2 `POST /internal/v1/cards/{cardId}/temporary-lock`
Body: `{ "customerId": "CIF-123", "channel": "MOBILE_APP", "requestId": "uuid", "actor": "session-party-id" }`
200: `{ "cardId", "lockState", "lockSource", "changed": true|false, "outcome": "LOCKED|ALREADY_LOCKED", "stateVersion", "lockedAt", "auditId" }`
- `lock_state = NONE` → `TEMP_LOCKED_CUSTOMER`, `changed=true`
- đã `TEMP_LOCKED_CUSTOMER` hoặc đã bị khóa bởi nguồn khác → `changed=false`, `outcome=ALREADY_LOCKED`, giữ nguyên `lock_source` cũ, **không** ghi audit, **không** gửi thông báo (TC 5)
- 403 `CARD-403-NOT-OWNER`, 404 `CARD-404-NOT-FOUND`, 422 `CARD-422-CORPORATE-NOT-SUPPORTED`, 400 `CARD-400-INVALID-REQUEST`, 409 `CARD-409-STATE-CONFLICT` (optimistic lock, retry được)

### 3.3 `POST /internal/v1/cards/{cardId}/temporary-unlock`
Body/response như 3.2, `outcome`: `UNLOCKED | ALREADY_ACTIVE | NOT_SELF_LOCKED`
- `TEMP_LOCKED_CUSTOMER` → `NONE`, `changed=true` (TC 8)
- `NONE` → 200 `changed=false, outcome=ALREADY_ACTIVE` (TC 10)
- `PERM_LOCKED_BANK | LOCKED_RISK | LOCKED_LEGAL` → **409 `CARD-409-LOCK-NOT-SELF`** (TC 9)
- 403/404/422 như trên (TC 11)

### 3.4 Audit + thông báo
- Audit ghi `auditId` trả trong response; `channel=MOBILE_APP`, `actor` = party trong session.
- Sau commit: gửi `notification-hub-api` (API hiện có, không sửa notification-hub) với `templateCode=CARD_TEMP_LOCKED` / `CARD_TEMP_UNLOCKED`, `customerId`, `cardLast4`, `channel=PUSH,SMS`. Dùng outbox + retry; lỗi thông báo **không** rollback khóa (TC 7, 13).

## 4. Hợp đồng `card-authorization-api`

Thứ tự kiểm tra mới: **(1) loại giao dịch → (2) trạng thái khóa → (3) hạn mức → (4) gian lận**.

1. `processingCode`/`messageType` là **hoàn tiền/ghi có** → **bỏ qua** bước 2, đi luồng hiện có (TC 18); giao dịch đã cấp phép trước đó chỉ được đối soát, không qua cấp phép lại (TC 17).
2. Giao dịch mới (POS/ECOM/rút tiền): gọi `GET .../lock-state`, timeout cứng **120 ms**.
   - `lockState = TEMP_LOCKED_CUSTOMER` → từ chối ngay: `approved=false`, `responseCode="CARD-423"`, `declineReason="CARD_TEMP_LOCKED"`, `amountHeld=0`; **không** gọi limit-service, không gọi fraud-evaluation, không giữ hạn mức, không ghi giao dịch (TC 14, 15, 20).
   - `NONE` → tiếp tục luồng cũ (`00`/`51`/`59` giữ nguyên — TC 19). Các `lockState` khác giữ nguyên hành vi hiện hành, **không** trả `CARD-423`.
   - timeout/lỗi đọc → decline theo đường kỹ thuật hiện có, **không** trả `CARD-423`.
3. `CARD-423` là mã nghiệp vụ nội bộ; ánh xạ ISO 8583 để cấu hình (ngoài phạm vi, giả định 10).
4. Ngân sách thời gian: lock-state ≤120 ms + limit ≤250 ms + fraud ≤200 ms (quá 200 ms → luật dự phòng) ⇒ tổng ≤ 800 ms; log metric riêng cho từng bước.

## 5. Hợp đồng `retail-bff-api`

Danh tính lấy từ session (`party-authentication-api`), **không** nhận `customerId` từ client; `credit-card` kiểm tra lại quyền sở hữu (2 lớp).

- `GET /v1/cards`, `GET /v1/cards/{cardId}`: thêm `lockState`, `lockSource`, `customerUnlockable`, `lockedAt`.
- `POST /v1/cards/{cardId}/lock-challenge` và `/unlock-challenge` → 200 `{ "challengeId", "expiresAt", "otpLength", "maskedPhone" }` (gọi `party-authentication-api`, không cache).
- `POST /v1/cards/{cardId}/temporary-lock` body `{ "challengeId", "otp", "requestId" }` → 200 `{ "cardId", "lockState", "changed", "outcome", "lockedAt" }`
- `POST /v1/cards/{cardId}/temporary-unlock` cùng dạng.
- Bảng mã lỗi chuẩn envelope `{ "code", "message", "requestId" }`:

| HTTP | `code` | Ý nghĩa |
|---|---|---|
| 401 | `AUTH-401-OTP-INVALID` / `AUTH-401-CHALLENGE-EXPIRED` | Xác thực sai/hết hạn → thẻ không đổi trạng thái (TC 3, 12) |
| 403 | `CARD-403-NOT-OWNER` | Không phải chủ thẻ (TC 4, 11) |
| 404 | `CARD-404-NOT-FOUND` | Không có thẻ |
| 409 | `CARD-409-LOCK-NOT-SELF` | Thẻ khóa bởi nguồn khác, không mở khóa được trên app (TC 9) |
| 422 | `CARD-422-CORPORATE-NOT-SUPPORTED` | Thẻ doanh nghiệp ngoài phạm vi |
| 503 | `CARD-503-UPSTREAM` | Lỗi hệ thống → app báo thất bại chung, không lộ chi tiết |

## 6. Hành vi `retail-mobile-app`

- Chi tiết thẻ & danh sách thẻ: badge theo `lockState` (`NONE` = Đang hoạt động, `TEMP_LOCKED_CUSTOMER` = Khóa tạm thời, nguồn khác = Đang khóa); **refetch, không dùng cache** sau khi khóa/mở khóa thành công (TC 1, 2, 8).
- Nút "Khóa tạm thời" chỉ hiện khi `lockState=NONE`; nút "Mở khóa" chỉ hiện khi `customerUnlockable=true`; trường hợp khóa bởi nguồn khác thì disable + thông điệp "Thẻ đang bị khóa bởi ngân hàng, không thể tự mở khóa".
- Luồng: nút → gọi `*-challenge` → màn hình nhập OTP (dùng component hiện có) → gọi lock/unlock với `requestId` UUID giữ nguyên khi thử lại. Hủy OTP → không gọi API, không đổi UI (TC 3, 12).
- Kết quả: `changed=true` → toast "Thẻ đã được khóa tạm thời"/"Đã mở khóa thẻ"; `outcome=ALREADY_LOCKED` → "Thẻ đã ở trạng thái khóa"; `ALREADY_ACTIVE` → "Thẻ đang hoạt động" (TC 5, 10).
- Mọi lỗi map sang thông điệp thân thiện theo `code`; **không** hiển thị mã `CARD-*`/stack/mã nội bộ.

## 7. Tài liệu (trong `cards/credit-card`, thư mục `cards/docs`)

- Sửa `cards/docs/cap-phep.md`: bổ sung mã `CARD-423` = thẻ đang khóa tạm thời; quy tắc kiểm tra khóa **trước** hạn mức/gian lận; ghi có/hoàn tiền không bị kiểm tra khóa; nêu rõ `CARD-423` không phải mã ISO 8583.
- Tạo mới `cards/docs/khoa-tam-thoi-the.md`: phạm vi (chỉ thẻ tín dụng KHCN, chỉ khóa do chính KH thực hiện), không tự hết hạn, phân biệt `lock_source`, điều kiện mở khóa, idempotent, audit, thông báo, xác thực OTP — thay thế 10 giả định ở mục 1 sau khi nghiệp vụ xác nhận.

## 8. Kiểm thử chính
`credit-card`: state machine, idempotent, owner check, unique constraint, audit, outbox. `card-authorization`: `CARD-423` cho POS/ECOM/ATM, không giữ hạn mức, refund vẫn qua, không đủ hạn mức vẫn `51`, fraud >200 ms vẫn kiểm khóa, tổng ≤800 ms, không có độ trễ sau khi khóa. `retail-bff`/`retail-mobile-app`: OTP sai/hủy, KH A trên thẻ KH B, khóa nguồn khác, refresh trạng thái, không lộ chi tiết kỹ thuật.


## Repo cần sửa
- cards/credit-card: Thêm trục trạng thái khóa tạm thời cho thẻ tín dụng (lock_state: NONE|TEMP_LOCKED_CUSTOMER|PERM_LOCKED_BANK|LOCKED_RISK|LOCKED_LEGAL, lock_source, locked_at/by, state_version, unique theo card_id). Bổ sung credit-card-api: GET /internal/v1/cards/{cardId}/lock-state (trả lockState, lockSource, authorizationBlocked, customerUnlockable, stateVersion; p99 <=100ms, đọc không cache); POST /internal/v1/cards/{cardId}/temporary-lock (body customerId, channel, requestId, actor; 200 kèm changed/outcome=LOCKED|ALREADY_LOCKED, auditId; idempotent: đã khóa thì changed=false, không ghi audit, không gửi thông báo); POST /internal/v1/cards/{cardId}/temporary-unlock (outcome=UNLOCKED|ALREADY_ACTIVE|NOT_SELF_LOCKED; thẻ khóa bởi nguồn khác trả 409 CARD-409-LOCK-NOT-SELF). Mã lỗi: CARD-403-NOT-OWNER, CARD-404-NOT-FOUND, CARD-422-CORPORATE-NOT-SUPPORTED, CARD-400-INVALID-REQUEST, CARD-409-STATE-CONFLICT. Bổ sung lockState/lockSource/customerUnlockable/lockedAt vào response chi tiết + danh sách thẻ hiện có (chỉ thêm field). Ghi bảng audit card_lock_audit (thẻ, khách hàng, thời điểm, actor, channel=MOBILE_APP, request_id) chỉ khi trạng thái đổi. Commit trạng thái TRƯỚC khi trả 200 (không khoảng trễ). Sau commit gửi thông báo qua notification-hub-api (templateCode CARD_TEMP_LOCKED/CARD_TEMP_UNLOCKED, kênh PUSH/SMS) bằng outbox + retry, lỗi thông báo không rollback khóa. Đảm bảo ghi có/hoàn tiền vào thẻ đang khóa vẫn được ghi nhận. Cập nhật cards/docs/cap-phep.md (thêm mã CARD-423 = thẻ đang khóa tạm thời, thứ tự kiểm tra khóa trước hạn mức/gian lận, refund/ghi có bỏ qua kiểm tra khóa) và tạo mới cards/docs/khoa-tam-thoi-the.md (phạm vi, đối tượng, nguồn khóa, điều kiện mở khóa, idempotent, audit, thông báo, OTP).
- cards/card-authorization: Chèn bước kiểm tra trạng thái khóa TRƯỚC hạn mức và gian lận: gọi GET /internal/v1/cards/{cardId}/lock-state với timeout cứng 120ms. Nếu lockState=TEMP_LOCKED_CUSTOMER thì từ chối ngay: approved=false, responseCode="CARD-423", declineReason=CARD_TEMP_LOCKED, amountHeld=0; KHÔNG gọi limit-service/fraud-evaluation, không giữ hạn mức, không ghi giao dịch. Giao dịch hoàn tiền/ghi có (refund/credit) bỏ qua bước kiểm tra khóa và đi luồng hiện có. Các lockState khác và trường hợp timeout/lỗi đọc giữ nguyên hành vi hiện hành, KHÔNG trả CARD-423. Giữ nguyên mã 00/51/59. Ghi log/metric thời gian từng bước, ngân sách tổng <=800ms, fraud-evaluation quá 200ms dùng luật dự phòng. CARD-423 là mã nghiệp vụ nội bộ, ánh xạ ISO 8583 để cấu hình (ngoài phạm vi). Bổ sung test cho POS/thanh toán trực tuyến/rút tiền, không giữ hạn mức, refund, và kiểm khóa vẫn chạy khi fraud-evaluation timeout.
- channels/retail-bff: Thêm endpoint cho mobile: POST /v1/cards/{cardId}/lock-challenge và /unlock-challenge (gọi party-authentication-api tạo OTP challenge, trả challengeId, expiresAt, otpLength, maskedPhone); POST /v1/cards/{cardId}/temporary-lock và /temporary-unlock (body challengeId, otp, requestId) → gọi credit-card-api. Danh tính khách hàng lấy từ session, KHÔNG nhận customerId từ client. Bổ sung lockState/lockSource/customerUnlockable/lockedAt vào GET /v1/cards và GET /v1/cards/{cardId}. Chuẩn hoá envelope lỗi {code,message,requestId} và map: 401 AUTH-401-OTP-INVALID / AUTH-401-CHALLENGE-EXPIRED (thẻ không đổi trạng thái), 403 CARD-403-NOT-OWNER, 404 CARD-404-NOT-FOUND, 409 CARD-409-LOCK-NOT-SELF, 422 CARD-422-CORPORATE-NOT-SUPPORTED, 503 CARD-503-UPSTREAM; không trả chi tiết kỹ thuật ra ngoài. Không cache trạng thái thẻ sau thao tác khóa/mở khóa.
- channels/retail-mobile-app: Cập nhật màn hình chi tiết thẻ và danh sách thẻ để hiển thị badge theo lockState (Đang hoạt động / Khóa tạm thời / Đang khóa) từ retail-bff-api, refetch dữ liệu (không dùng cache) sau khi khóa/mở khóa thành công. Nút 'Khóa tạm thời' chỉ hiện khi lockState=NONE; nút 'Mở khóa' chỉ hiện khi customerUnlockable=true, trường hợp khóa bởi nguồn khác thì disable kèm thông điệp 'Thẻ đang bị khóa bởi ngân hàng, không thể tự mở khóa'. Luồng: bấm nút → gọi *-challenge → màn hình nhập OTP (dùng lại component hiện có) → gọi temporary-lock/unlock với requestId UUID giữ nguyên khi thử lại; hủy OTP thì không gọi API. Xử lý outcome: ALREADY_LOCKED → 'Thẻ đã ở trạng thái khóa', ALREADY_ACTIVE → 'Thẻ đang hoạt động', thành công → toast tương ứng. Map mọi mã lỗi sang thông điệp thân thiện, không hiển thị mã CARD-*/stack/mã nội bộ.

## Đã xét, không sửa
- cards/card-clearing: Chỉ gọi credit-card-api để đối soát/bù trừ; thay đổi hợp đồng là bổ sung field nên tương thích ngược, không cần sửa code. Cần test hồi quy: ghi có/hoàn tiền và giao dịch đã cấp phép trước khi khóa vẫn xử lý bình thường trên thẻ đang khóa tạm thời.
- channels/notification-hub: Dùng API hiện có (notification-hub-api) để gửi thông báo khóa/mở khóa; chỉ thêm caller mới từ cards/credit-card, không đổi code notification-hub.
- channels/party-authentication: Dùng nguyên API tạo/kiểm tra OTP challenge và session hiện có cho bước xác thực lại; không đổi hợp đồng.
- risk/fraud-evaluation: Không đổi ngưỡng gian lận (<60 qua, 60–84 xác thực thêm, >=85 chặn) và không đổi hành vi timeout 200ms; card-authorization chỉ gọi sau bước kiểm tra khóa.
- cards/limit-service: Không đổi API hạn mức; card-authorization chỉ bỏ qua bước gọi limit-service khi thẻ đang khóa tạm thời.