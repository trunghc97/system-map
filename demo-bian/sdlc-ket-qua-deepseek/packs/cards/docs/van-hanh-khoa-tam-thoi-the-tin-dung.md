# Vận hành: Khách hàng tự khóa/mở khóa tạm thời thẻ tín dụng trên app + từ chối giao dịch `CARD-423`

Tài liệu vận hành (runbook) cho tính năng vừa triển khai. Dùng để tra: luồng, quy tắc, từng mã lỗi
(và service trả mã đó), nơi xử lý. Tài liệu nghiệp vụ chi tiết nằm trong `cards/credit-card`:
`docs/cap-phep.md`, `docs/khoa-tam-thoi-the.md`; hợp đồng API ở `openapi.yaml` của từng repo.

## 1. Service tham gia (thứ tự ảnh hưởng theo dependency)

| Repo | Owner | Vai trò trong tính năng | API/điểm vào chính |
|---|---|---|---|
| `cards/credit-card` | cards-team | **Nguồn sự thật** trục trạng thái khóa thẻ; state machine khóa/mở khóa; audit; outbox thông báo | `credit-card-api`: `GET /internal/v1/cards/{cardId}/lock-state`, `POST /internal/v1/cards/{cardId}/temporary-lock`, `POST /internal/v1/cards/{cardId}/temporary-unlock`; bổ sung field `lockState/lockSource/customerUnlockable/lockedAt` vào chi tiết + danh sách thẻ (`/credit-card/{id}/retrieve`, `/credit-card/list`) |
| `cards/card-authorization` | cards-team | Cấp phép thời gian thực; kiểm tra khóa **trước** hạn mức và gian lận; trả `CARD-423` | `POST /card-authorization/initiate` |
| `cards/card-clearing` | cards-team | Không sửa; chỉ dùng `credit-card-api` (thay đổi tương thích ngược). Chỉ cần test hồi quy ghi có/hoàn tiền trên thẻ đang khóa | — |
| `channels/retail-bff` | channels-team | API cho mobile: challenge OTP + lock/unlock, danh tính lấy từ session, map lỗi, không cache | `retail-bff-api`: `GET /v1/cards`, `GET /v1/cards/{cardId}`, `POST /v1/cards/{cardId}/lock-challenge`, `/unlock-challenge`, `/temporary-lock`, `/temporary-unlock` |
| `channels/retail-mobile-app` | channels-team | UI: badge trạng thái, nút khóa/mở khóa, màn hình OTP, thông điệp thân thiện, refetch không cache | `src/cards/cardController.ts`, `cardLockFlow.ts`, `lockState.ts`, `screens/otpScreen.ts`, `api/errorMessages.ts` |

Hạ tầng đã có, **không sửa**: `channels/notification-hub` (nhận thông báo từ `credit-card`), `channels/party-authentication` (OTP challenge/verify), `risk/fraud-evaluation`, `cards/limit-service`.
Quan hệ mới phát sinh: `cards/credit-card` → `channels/notification-hub` (gửi thông báo khóa/mở khóa thành công).

## 2. Mô hình trạng thái trong `cards/credit-card`

Trạng thái khóa là **trục riêng**, không ghi đè `status` vòng đời (`ACTIVE | BLOCKED | CLOSED`). Một bản ghi/card, **unique theo `card_id`** (không sinh bản ghi trùng).

- `lock_state`: `NONE` | `TEMP_LOCKED_CUSTOMER` | `PERM_LOCKED_BANK` | `LOCKED_RISK` | `LOCKED_LEGAL`
- `lock_source`: `CUSTOMER_APP` | `BANK_OPERATIONS` | `RISK` | `LEGAL` | `null`
- `locked_at`, `locked_by`, `lock_channel`, `state_version` (tăng mỗi lần đổi trạng thái, optimistic lock), `updated_at`
- Suy diễn: `authorizationBlocked = lock_state != NONE`; `customerUnlockable = lock_state == TEMP_LOCKED_CUSTOMER`
- Mở khóa (`-> NONE`) xóa dấu vết khóa: `lock_source/locked_at/locked_by/lock_channel = null`

Ánh xạ nguồn khóa: `TEMP_LOCKED_CUSTOMER → CUSTOMER_APP`, `PERM_LOCKED_BANK → BANK_OPERATIONS`, `LOCKED_RISK → RISK`, `LOCKED_LEGAL → LEGAL`, `NONE → null`.

## 3. Luồng khóa tạm thời (mobile)

1. App gọi `POST /v1/cards/{cardId}/lock-challenge` (BFF) → BFF kiểm tra thẻ tồn tại + thuộc khách trong **session** (gọi `credit-card-api`, không cache) **trước** khi tạo challenge (để không lộ `maskedPhone` của thẻ người khác) → gọi `party-authentication-api` tạo OTP challenge, purpose `CARD_TEMP_LOCK` → trả `{challengeId, expiresAt, otpLength, maskedPhone}`.
2. App hiện màn hình OTP (dùng lại `OtpInput`). Khách hủy → **không gọi API**, UI không đổi.
3. App gọi `POST /v1/cards/{cardId}/temporary-lock` với body `{challengeId, otp, requestId}` (body **không có** `customerId`/`partyId`).
4. BFF xác thực OTP tại `party-authentication-api` (đúng party trong session, đúng cardId trên path, đúng purpose `CARD_TEMP_LOCK`) **trước** khi gọi `credit-card-api`.
5. BFF gọi `credit-card-api` `POST /internal/v1/cards/{cardId}/temporary-lock` với `customerId`, `actor` = party trong session, `channel=MOBILE_APP`, `requestId`.
6. `credit-card` kiểm tra lại: tham số hợp lệ → tồn tại thẻ → đúng chủ → không phải thẻ doanh nghiệp → state machine.
   `NONE → TEMP_LOCKED_CUSTOMER`: ghi trong **một transaction** `card_lock` (compare-and-set theo `state_version`) + `card_lock_audit` + outbox thông báo; **commit xong mới trả 200** (`changed=true`, `outcome=LOCKED`, `auditId`) → không có khoảng trễ giữa lúc app báo thành công và lúc giao dịch bị chặn.
7. Sau commit, `CardLockNotificationDispatcher` gửi outbox sang `notification-hub-api`, có retry; **lỗi thông báo không rollback khóa**, không làm hỏng response 200.
8. App nhận `outcome` → toast → **refetch** chi tiết thẻ và danh sách thẻ (không cache).

## 4. Luồng mở khóa tạm thời (mobile)

Tương tự mục 3 với `unlock-challenge` (purpose `CARD_TEMP_UNLOCK`) và `POST /v1/cards/{cardId}/temporary-unlock`:
`TEMP_LOCKED_CUSTOMER → NONE`, `changed=true`, `outcome=UNLOCKED`, audit `action=UNLOCK`, outbox `CARD_TEMP_UNLOCKED`.

- Thẻ khóa bởi nguồn khác (`PERM_LOCKED_BANK`/`LOCKED_RISK`/`LOCKED_LEGAL`): **không mở khóa được trên app** → `credit-card` trả `409 CARD-409-LOCK-NOT-SELF` (`outcome=NOT_SELF_LOCKED`), trạng thái giữ nguyên. App disable nút + hiện "Thẻ đang bị khóa bởi ngân hàng, không thể tự mở khóa" (khi `customerUnlockable=false` và `lockState != NONE`).

## 5. Luồng cấp phép với `CARD-423` (`cards/card-authorization`)

Thứ tự kiểm tra: **(1) loại giao dịch → (2) trạng thái khóa → (3) hạn mức → (4) gian lận**.

1. `TransactionType.resolve(channel, processingCode, messageType)`:
   - `processingCode` bắt đầu `20`/`21` → `REFUND`; `22` hoặc `messageType` `0220`/`0320` → `CREDIT` → **bỏ qua** bước kiểm tra khóa, đi luồng hiện có (ghi có/hoàn tiền trên thẻ đang khóa vẫn được ghi nhận, vẫn tuân theo hạn mức hiện hành).
   - còn lại: `ATM`/`processingCode` `01*` → `ATM_WITHDRAWAL`; channel `ECOM`/`ECOMMERCE`/`ONLINE` → `ECOMMERCE`; khác → `PURCHASE_POS` → **có** kiểm tra khóa.
2. Gọi `GET /internal/v1/cards/{cardId}/lock-state` (không cache) với timeout cứng **120 ms** (`HttpLockStateGateway`, mọi lỗi/timeout/404 → `unavailable`).
   - `lockState = TEMP_LOCKED_CUSTOMER` → từ chối ngay: `approved=false`, `responseCode="CARD-423"`, `declineReason=CARD_TEMP_LOCKED`, `amountHeld=0`; **không** gọi `limit-service`, **không** gọi `fraud-evaluation`, **không** giữ hạn mức, **không** ghi giao dịch.
   - `unavailable` (lỗi/timeout >120 ms): từ chối kỹ thuật `96`, `declineReason=LOCK_STATE_UNAVAILABLE`, **không** trả `CARD-423`.
   - `lockState` khác (`NONE`, `PERM_LOCKED_BANK`, `LOCKED_RISK`, `LOCKED_LEGAL`) hoặc giá trị lạ/thiếu (coi như `NONE`): đi tiếp luồng hiện hành, **không** trả `CARD-423`.
3. Hạn mức (`limit-service`, timeout 250 ms): vượt → `51` `INSUFFICIENT_LIMIT`; không đọc được → `96` `LIMIT_UNAVAILABLE`.
4. Gian lận (`risk/fraud-evaluation`, timeout 200 ms; ngân sách còn lại = `800 ms − elapsed`, lấy `min`): điểm `>= 85` → `59` `FRAUD_SUSPECTED` + nhả hạn mức; điểm `< 85` → `00`; quá 200 ms/không có điểm → **luật dự phòng**: `amountMinor > 2_000_000` thì từ chối `59`, ngược lại cho qua `00`.
5. Ngân sách: 120 + 250 + 200 = 570 ms ≤ **800 ms**. Mỗi bước ghi log/metric qua `StepRecorder`: `step=lock-state|limit|fraud|authorize`, `elapsedMs`, `outcome` (`FALLBACK_DECLINE`/`FALLBACK_ALLOW` cho luật dự phòng).

Ghi chú: `CARD-423` là mã nghiệp vụ nội bộ, **không phải mã ISO 8583**; ánh xạ ISO 8583 cấu hình ở tầng chuyển mạch (ngoài phạm vi). Giao dịch đã cấp phép trước thời điểm khóa không qua cấp phép lại (chỉ đối soát), không bị từ chối `CARD-423`.

## 6. Quy tắc idempotent

| Thao tác | Trạng thái hiện tại | Kết quả |
|---|---|---|
| temporary-lock | `NONE` | 200 `changed=true`, `outcome=LOCKED`, ghi audit + outbox |
| temporary-lock | đã khóa (bất kể nguồn) | 200 `changed=false`, `outcome=ALREADY_LOCKED`, **giữ nguyên `lock_source` cũ**, `auditId=null`, không audit, không thông báo, không commit |
| temporary-unlock | `TEMP_LOCKED_CUSTOMER` | 200 `changed=true`, `outcome=UNLOCKED`, audit + outbox |
| temporary-unlock | `NONE` | 200 `changed=false`, `outcome=ALREADY_ACTIVE`, không audit, không thông báo |
| temporary-unlock | `PERM_LOCKED_BANK`/`LOCKED_RISK`/`LOCKED_LEGAL` | 409 `CARD-409-LOCK-NOT-SELF` (`outcome=NOT_SELF_LOCKED`) |

Xung đột ghi đồng thời (`state_version` lệch) → `409 CARD-409-STATE-CONFLICT`, không audit/thông báo, thử lại được.

## 7. Audit và thông báo

- Bảng `card_lock_audit`: `audit_id, card_id, customer_id, action(LOCK|UNLOCK), from_state, to_state, channel, actor, request_id, created_at`.
  **Chỉ ghi khi trạng thái thực sự đổi** (`changed=true`), cùng transaction với trạng thái khóa. `channel=MOBILE_APP`, `actor` = party trong session, `request_id` = `requestId` (UUID) kênh gửi.
- Outbox thông báo: ghi cùng transaction; `CardLockNotificationDispatcher` lấy tối đa 50 bản ghi/lượt (`claimPending`), gửi thành công → `markSent`, lỗi → `markRetry` (backoff; quá số lần tối đa → dead-letter).
  Nội dung: `templateCode = CARD_TEMP_LOCKED | CARD_TEMP_UNLOCKED`, `customerId`, `cardLast4`, `channels = [PUSH, SMS]`, `requestId`. Không gửi cho thao tác idempotent (`changed=false`).

## 8. Bảng mã lỗi đầy đủ (đúng mã, service trả)

### 8.1 `cards/credit-card` (`credit-card-api`)

| HTTP | Mã | Khi nào |
|---|---|---|
| 400 | `CARD-400-INVALID-REQUEST` | Thiếu `customerId`/`channel`/`requestId`/`actor`, hoặc `cardId` rỗng |
| 403 | `CARD-403-NOT-OWNER` | `customerId` không khớp chủ thẻ (A thao tác trên thẻ B) |
| 404 | `CARD-404-NOT-FOUND` | Không có thẻ (áp cho cả `lock-state`, lock, unlock, chi tiết thẻ) |
| 409 | `CARD-409-STATE-CONFLICT` | Optimistic lock theo `state_version` lệch (thử lại được) |
| 409 | `CARD-409-LOCK-NOT-SELF` | Mở khóa thẻ bị khóa bởi nguồn khác (`outcome=NOT_SELF_LOCKED`) |
| 422 | `CARD-422-CORPORATE-NOT-SUPPORTED` | Thẻ doanh nghiệp (`cardType=CORPORATE`), ngoài phạm vi |

### 8.2 `cards/card-authorization` (mã phản hồi cấp phép)

| `responseCode` | `declineReason` | Ý nghĩa |
|---|---|---|
| `00` | — | Chấp nhận |
| `51` | `INSUFFICIENT_LIMIT` | Không đủ hạn mức (giữ nguyên) |
| `59` | `FRAUD_SUSPECTED` | Nghi ngờ gian lận / luật dự phòng từ chối (giữ nguyên) |
| `CARD-423` | `CARD_TEMP_LOCKED` | Thẻ đang khóa tạm thời do chính khách hàng (`TEMP_LOCKED_CUSTOMER`) |
| `96` | `LOCK_STATE_UNAVAILABLE` / `LIMIT_UNAVAILABLE` | Từ chối kỹ thuật khi đọc lỗi/timeout bước khóa hoặc hạn mức |

### 8.3 `channels/retail-bff` (`retail-bff-api`, envelope `{code, message, requestId}`)

| HTTP | Mã | Khi nào |
|---|---|---|
| 401 | `AUTH-401-OTP-INVALID` | OTP sai (xác thực ở `party-authentication-api` thất bại trước khi gọi `credit-card-api`) |
| 401 | `AUTH-401-CHALLENGE-EXPIRED` | Challenge hết hạn |
| 403 | `CARD-403-NOT-OWNER` | Thẻ không thuộc khách trong session |
| 404 | `CARD-404-NOT-FOUND` | Không có thẻ |
| 409 | `CARD-409-LOCK-NOT-SELF` | Thẻ khóa bởi nguồn khác, không tự mở khóa được |
| 422 | `CARD-422-CORPORATE-NOT-SUPPORTED` | Thẻ doanh nghiệp |
| 503 | `CARD-503-UPSTREAM` | Mọi lỗi khác (upstream không có mã, timeout, lỗi runtime) — message thân thiện, không chi tiết kỹ thuật |

Lưu ý vận hành: BFF map mọi mã upstream không thuộc danh sách trên (kể cả `CARD-409-STATE-CONFLICT` và `CARD-400-INVALID-REQUEST`) về `CARD-503-UPSTREAM`; do đó nhánh retry `CARD-409-STATE-CONFLICT` trong `retail-mobile-app` hiện không được kích hoạt qua BFF — cần xử lý ở tầng BFF nếu muốn thử lại tự động.

## 9. Hành vi app (`channels/retail-mobile-app`)

- Badge theo `lockState`: `NONE` = "Đang hoạt động", `TEMP_LOCKED_CUSTOMER` = "Khóa tạm thời", nguồn khác = "Đang khóa".
- Nút "Khóa tạm thời" chỉ hiện khi `lockState=NONE`; nút "Mở khóa" chỉ bấm được khi `customerUnlockable=true`; khóa bởi nguồn khác thì disable + thông điệp `LOCKED_BY_BANK_MESSAGE`.
- `CardLockFlow`: `MAX_OTP_ATTEMPTS = 3`, `MAX_CONFLICT_RETRIES = 2`; `requestId` UUID sinh một lần cho cả luồng, **giữ nguyên** khi thử lại; hủy OTP → không gọi API.
- Toast theo `outcome`: `ALREADY_LOCKED` → "Thẻ đã ở trạng thái khóa"; `ALREADY_ACTIVE` → "Thẻ đang hoạt động"; `NOT_SELF_LOCKED` → thông điệp thẻ bị khóa bởi ngân hàng; còn lại → "Thẻ đã được khóa tạm thời"/"Đã mở khóa thẻ".
- Sau thành công: refetch `GET /v1/cards/{cardId}` và `GET /v1/cards`; `HttpClient` dùng `cache: 'no-store'`. Mọi lỗi map qua `friendlyMessage(code)`, không hiển thị mã `CARD-*`/`AUTH-*`, stack hay mã nội bộ.

## 10. Điểm cần theo dõi khi vận hành

- `credit-card`: tỉ lệ lỗi và p99 của `GET /internal/v1/cards/{cardId}/lock-state` (SLO p99 ≤ 100 ms, đọc không cache); `CARD-409-STATE-CONFLICT` (dấu hiệu ghi đồng thời); outbox tồn đọng / dead-letter (thông báo không rollback khóa nên khóa vẫn đúng dù thông báo lỗi).
- `card-authorization`: thời gian từng bước (`step=lock-state/limit/fraud`), tỉ lệ `CARD-423`, tỉ lệ `96` với `LOCK_STATE_UNAVAILABLE` (dấu hiệu `credit-card` chậm/timeout 120 ms), tỉ lệ `fraud:FALLBACK_*`.
- `retail-bff`: tỉ lệ `CARD-503-UPSTREAM`.
- Danh tính: `retail-bff` chỉ lấy `customerId`/`partyId` từ session (không nhận từ client); `credit-card` kiểm tra lại quyền sở hữu (2 lớp).

## 11. Kiểm thử hồi quy trọng yếu (map tiêu chí chấp nhận)

| Nội dung | Repo/test |
|---|---|
| State machine, idempotent, owner check, thẻ doanh nghiệp, audit, `stateVersion`, commit trước khi trả 200 | `cards/credit-card`: `CardLockServiceTest` |
| Đọc lock-state, chi tiết + danh sách thẻ, suy diễn trạng thái, bộ mã lỗi | `cards/credit-card`: `CardLockQueryTest` |
| Outbox + gửi `notification-hub-api`, retry, không rollback khóa | `cards/credit-card`: `CardLockNotificationTest` |
| Tài liệu `cap-phep.md` / `khoa-tam-thoi-the.md` / `openapi.yaml` | `cards/credit-card`: `CardLockDocsTest` |
| `CARD-423` cho POS/ECOM/ATM, không giữ hạn mức, refund bỏ qua kiểm khóa, `51`/`59` giữ nguyên, hiệu lực tức thì | `cards/card-authorization`: `CardAuthorizationLockTest`, `ZzProbeTest` |
| Ngân sách ≤ 800 ms, timeout 120 ms, fraud > 200 ms dùng luật dự phòng | `cards/card-authorization`: `CardAuthorizationBudgetTest`, `ZzBudgetTest`, `HttpLockStateGatewayTest` |
| OTP trước khi đổi trạng thái, danh tính từ session, không cache, không lộ `maskedPhone` thẻ người khác, envelope lỗi | `channels/retail-bff`: `CardLockServiceTest`, `CardLockFlowTest`, `ContractTest`, `ErrorEnvelopeTest`, `AAProbeTest` |
| Badge/nút theo `lockState`, luồng OTP, toast outcome, refetch không cache | `channels/retail-mobile-app`: `cardController.ts`, `cardLockFlow.ts`, `lockState.ts`, `errorMessages.ts` |
