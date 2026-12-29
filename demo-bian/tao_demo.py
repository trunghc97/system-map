#!/usr/bin/env python3
"""Sinh bộ demo ngân hàng theo BIAN: kho tri thức (packs/) và repo Git giả (ws/).

Chạy lại: python3 tao_demo.py   (xóa và tạo lại packs/, ws/, config.yaml, .mcp.json)
Thêm repo: thêm một dòng vào TEAMS. Mọi dữ liệu đều là giả.
"""
import json
import re
import shutil
import subprocess
from pathlib import Path

from bian_v9 import DOMAINS, LANDSCAPE, V14

HERE = Path(__file__).resolve().parent
GIT = "git.example.local"

# team: (tên hiển thị, visibility, [repo])
# repo: (tên, service domain của BIAN 9.0 (xem bian_v9.py), mô tả, từ khóa, repo mà nó gọi tới)
# Mỗi repo cung cấp một API tên "<repo>-api". Repo trùng tên thì ghi "team/repo".
TEAMS = {
    "party": ("Khách hàng và đối tác", "group", [
        ("party-directory", "Party Reference Data Directory", "Hồ sơ gốc của khách hàng cá nhân và doanh nghiệp", "hồ sơ khách hàng, CIF, thông tin khách hàng", []),
        ("party-lifecycle", "Party Lifecycle Management", "Định danh khách hàng mới và rà soát hồ sơ định kỳ", "KYC, eKYC, định danh, mở khách hàng", ["party-directory", "aml-screening"]),
        ("customer-agreement", "Customer Agreement", "Quản lý hợp đồng khung giữa ngân hàng và khách hàng", "hợp đồng, điều khoản, ký điện tử", ["party-directory"]),
        ("legal-entity-directory", "Legal Entity Directory", "Pháp nhân, cơ cấu sở hữu và người đại diện của doanh nghiệp", "pháp nhân, người đại diện, chủ sở hữu hưởng lợi", ["party-directory"]),
        ("customer-relationship", "Customer Relationship Management", "Phân công cán bộ quản lý và kế hoạch chăm sóc khách hàng", "cán bộ quản lý khách hàng, RM, chăm sóc khách hàng", ["party-directory", "customer-event-history"]),
        ("customer-event-history", "Customer Event History", "Dòng thời gian các sự kiện đáng chú ý của khách hàng", "lịch sử khách hàng, sự kiện khách hàng", []),
        ("customer-eligibility", "Customer Product and Service Eligibility", "Kiểm tra khách hàng có đủ điều kiện dùng sản phẩm", "đủ điều kiện, điều kiện sản phẩm", ["product-directory", "party-directory", "credit-rating"]),
    ]),
    "product": ("Sản phẩm và dữ liệu thị trường", "group", [
        ("product-directory", "Product Directory", "Danh mục sản phẩm, biểu phí và điều kiện áp dụng", "sản phẩm, biểu phí, phí dịch vụ", []),
        ("interest-rate", "Product Directory", "Biểu lãi suất huy động và cho vay theo kỳ hạn", "lãi suất, biểu lãi suất, kỳ hạn", ["product-directory"]),
        ("market-data", "Market Information Management", "Thu thập tỷ giá và dữ liệu thị trường từ nhà cung cấp", "tỷ giá, ngoại tệ, dữ liệu thị trường", []),
        ("discount-pricing", "Discount Pricing", "Chính sách giảm phí và ưu đãi giá theo nhóm khách hàng", "giảm phí, ưu đãi giá, miễn phí", ["product-directory"]),
    ]),
    "channels": ("Kênh số", "group", [
        ("retail-mobile-app", "E-Branch Operations", "Ứng dụng mobile banking cho khách hàng cá nhân", "ứng dụng mobile, màn hình mobile, app cá nhân", ["retail-bff"]),
        ("retail-bff", "E-Branch Operations", "Lớp API gom dữ liệu cho mobile banking cá nhân", "bff cá nhân, api mobile", ["party-authentication", "current-account", "savings-account", "payment-order", "credit-card", "card-billing", "standing-order", "party-directory"]),
        ("corporate-portal", "E-Branch Operations", "Cổng ngân hàng điện tử cho khách hàng doanh nghiệp", "web doanh nghiệp, duyệt lệnh, cổng doanh nghiệp", ["party-authentication", "access-entitlement", "corporate-current-account", "current-account", "payment-order", "letter-of-credit", "corporate-loan", "cash-management"]),
        ("party-authentication", "Party Authentication", "Đăng nhập, OTP và quản lý phiên cho mọi kênh", "đăng nhập, OTP, sinh trắc học, phiên", ["party-directory"]),
        ("notification-hub", "Correspondence", "Gửi SMS, email và thông báo đẩy cho khách hàng", "SMS, email, thông báo, push, biến động số dư", ["party-directory"]),
        ("access-entitlement", "Customer Access Entitlement", "Quyền dùng kênh, tài khoản và tính năng của từng người dùng", "phân quyền người dùng, quyền truy cập kênh, ủy quyền", ["party-directory"]),
        ("transaction-authorization", "Transaction Authorization", "Xác nhận lại giao dịch nhạy cảm bằng yếu tố thứ hai", "xác nhận giao dịch, xác thực giao dịch, smart OTP", ["party-authentication"]),
        ("contact-center", "Contact Center Operations", "Tổng đài, trò chuyện trực tuyến và phân luồng cuộc gọi", "tổng đài, chat, cuộc gọi", ["party-directory", "servicing-case", "customer-event-history"]),
        ("branch-teller", "Branch Location Operations", "Giao dịch tại quầy của chi nhánh", "quầy giao dịch, giao dịch viên, chi nhánh", ["party-directory", "current-account", "payment-order", "central-cash"]),
        ("atm-network", "ATM Network Operations", "Vận hành mạng lưới ATM và rút tiền", "ATM, CDM, rút tiền mặt", ["card-authorization"]),
    ]),
    "sales": ("Bán hàng và chăm sóc", "group", [
        ("customer-offer", "Customer Offer", "Điều phối quy trình chào bán và mở sản phẩm mới", "chào bán, mở sản phẩm, đăng ký sản phẩm", ["product-directory", "party-lifecycle", "credit-rating"]),
        ("campaign-execution", "Customer Campaign Execution", "Chạy chiến dịch tiếp thị theo tập khách hàng", "chiến dịch, khuyến mãi, tiếp thị", ["party-directory", "notification-hub"]),
        ("servicing-case", "Customer Case Management", "Tiếp nhận và xử lý khiếu nại, tra soát", "khiếu nại, tra soát, yêu cầu hỗ trợ", ["party-directory", "payment-execution"]),
        ("lead-opportunity", "Lead/Opportunity Management", "Theo dõi khách hàng tiềm năng và cơ hội bán", "khách hàng tiềm năng, lead, cơ hội bán", ["party-directory", "customer-relationship"]),
        ("servicing-order", "Servicing Order", "Yêu cầu thay đổi thông tin hoặc dịch vụ của khách hàng", "đổi thông tin, yêu cầu dịch vụ, đổi địa chỉ", ["party-directory", "customer-agreement"]),
    ]),
    "deposits": ("Tài khoản và tiền gửi", "group", [
        ("current-account", "Current Account", "Tài khoản thanh toán: mở, đóng, phong tỏa và số dư", "tài khoản thanh toán, số dư, phong tỏa tài khoản", ["position-keeping", "product-directory", "party-directory"]),
        ("savings-account", "Savings Account", "Tiết kiệm không kỳ hạn và tích lũy mục tiêu", "tiết kiệm, tích lũy, sổ tiết kiệm", ["position-keeping", "interest-rate"]),
        ("term-deposit", "Deposit Account", "Tiền gửi có kỳ hạn, tái tục và tất toán trước hạn", "tiền gửi có kỳ hạn, tái tục, tất toán trước hạn", ["position-keeping", "interest-rate", "current-account"]),
        ("position-keeping", "Position Keeping", "Sổ giao dịch chi tiết và tính số dư theo thời gian thực", "sổ phụ, bút toán chi tiết, lịch sử giao dịch", []),
        ("standing-order", "Standing Order", "Lệnh chuyển tiền định kỳ theo lịch khách đặt", "chuyển tiền định kỳ, lệnh định kỳ, đặt lịch chuyển tiền", ["payment-order", "current-account", "notification-hub"]),
        ("corporate-current-account", "Corporate Current Account", "Tài khoản thanh toán của doanh nghiệp và thấu chi", "tài khoản doanh nghiệp, thấu chi doanh nghiệp", ["position-keeping", "product-directory", "legal-entity-directory"]),
        ("virtual-account", "Virtual Account", "Tài khoản ảo để thu hộ và nhận diện người nộp", "tài khoản ảo, tài khoản định danh, thu hộ", ["corporate-current-account"]),
        ("customer-position", "Customer Position", "Tổng hợp tài sản và dư nợ của một khách hàng", "tổng tài sản, vị thế khách hàng, tổng dư nợ", ["current-account", "savings-account", "term-deposit", "consumer-loan", "credit-card"]),
    ]),
    "lending": ("Cho vay", "group", [
        ("consumer-loan", "Consumer Loan", "Vay tiêu dùng: giải ngân, lịch trả nợ và thu nợ", "vay tiêu dùng, giải ngân, trả nợ", ["credit-rating", "current-account", "interest-rate"]),
        ("mortgage-loan", "Mortgage Loan", "Vay mua nhà có tài sản bảo đảm", "vay mua nhà, thế chấp, vay thế chấp", ["credit-rating", "collateral-management", "current-account", "interest-rate"]),
        ("corporate-loan", "Corporate Loan", "Hạn mức và khế ước vay của khách hàng doanh nghiệp", "vay doanh nghiệp, khế ước, hạn mức tín dụng", ["credit-rating", "collateral-management", "current-account"]),
        ("collateral-management", "Collateral Asset Administration", "Quản lý, định giá và giải chấp tài sản bảo đảm", "tài sản bảo đảm, định giá, giải chấp", ["party-directory"]),
        ("loan-underwriting", "Underwriting", "Thẩm định và quyết định phê duyệt hồ sơ vay", "thẩm định, phê duyệt hồ sơ vay", ["credit-rating", "collateral-management", "document-services"]),
        ("loan-disbursement", "Disbursement", "Kiểm tra điều kiện và giải ngân theo khế ước", "điều kiện giải ngân, lệnh giải ngân", ["current-account", "payment-order"]),
        ("delinquent-account", "Delinquent Account Handling", "Theo dõi khoản vay quá hạn và nhắc nợ", "quá hạn, nhắc nợ, nhóm nợ", ["consumer-loan", "mortgage-loan", "notification-hub"]),
        ("account-recovery", "Account Recovery", "Thu hồi và xử lý nợ xấu", "nợ xấu, thu hồi nợ, xử lý nợ", ["delinquent-account", "collateral-management"]),
        ("syndicated-loan", "Syndicated Loan", "Cho vay hợp vốn cùng các ngân hàng khác", "hợp vốn, đồng tài trợ", ["corporate-loan", "swift-gateway"]),
        ("leasing", "Leasing", "Cho thuê tài chính máy móc và phương tiện", "cho thuê tài chính, thuê mua", ["credit-rating", "corporate-loan"]),
    ]),
    "cards": ("Thẻ", "group", [
        ("credit-card", "Credit Card", "Thẻ tín dụng: phát hành, trạng thái thẻ và dư nợ", "thẻ tín dụng, trạng thái thẻ, phát hành thẻ", ["credit-rating", "party-directory", "cards/limit-service"]),
        ("card-authorization", "Card Authorization", "Cấp phép giao dịch thẻ theo thời gian thực", "cấp phép thẻ, chuẩn chi, ISO 8583", ["credit-card", "fraud-evaluation", "current-account", "cards/limit-service"]),
        ("card-clearing", "Card Clearing", "Đối soát và bù trừ với tổ chức thẻ", "bù trừ thẻ, đối soát thẻ, tổ chức thẻ", ["credit-card", "financial-accounting"]),
        ("limit-service", "Credit Card", "Hạn mức chi tiêu theo từng thẻ và loại giao dịch", "hạn mức thẻ, hạn mức chi tiêu", []),
        ("card-billing", "Card Billing & Payments", "Lập sao kê thẻ, tính số tiền tối thiểu và ghi nhận thanh toán", "sao kê thẻ, số tiền thanh toán tối thiểu, kỳ sao kê, lãi thẻ", ["credit-card", "product-directory", "notification-hub"]),
        ("card-case", "Card Case", "Hồ sơ tra soát giao dịch thẻ và đòi bồi hoàn với tổ chức thẻ", "tra soát thẻ, giao dịch thẻ bị tranh chấp, chargeback, bồi hoàn", ["credit-card", "card-clearing", "notification-hub"]),
        ("card-collections", "Card Collections", "Thu hồi dư nợ thẻ quá hạn", "nợ thẻ quá hạn, thu hồi nợ thẻ", ["card-billing", "credit-card"]),
        ("card-device", "Issued Device Administration", "In, giao và kích hoạt thẻ vật lý, quản lý PIN", "in thẻ, giao thẻ, kích hoạt thẻ, PIN", ["credit-card", "party-directory"]),
        ("card-switch", "Card Transaction Switch", "Chuyển mạch giao dịch thẻ với tổ chức thẻ", "chuyển mạch thẻ, Visa, Mastercard, NAPAS thẻ", ["card-authorization"]),
        ("card-ecommerce-gateway", "Card eCommerce Gateway", "Xác thực thanh toán thẻ trực tuyến 3-D Secure", "3DS, thanh toán thẻ trực tuyến", ["card-authorization", "party-authentication"]),
        ("merchant-acquiring", "Merchant Acquiring Facility", "Chấp nhận thẻ và quyết toán cho đơn vị bán hàng", "đơn vị chấp nhận thẻ, POS, merchant", ["card-switch", "current-account", "legal-entity-directory"]),
        ("reward-points", "Reward Points Account", "Tích điểm và số dư điểm thưởng của chủ thẻ", "điểm thưởng, tích điểm, hoàn tiền thẻ", ["credit-card", "card-clearing"]),
    ]),
    "payments": ("Thanh toán", "group", [
        ("payment-order", "Payment Order", "Tiếp nhận, kiểm tra và định tuyến lệnh chuyển tiền", "lệnh chuyển tiền, chuyển khoản, định tuyến lệnh", ["payment-execution", "fraud-evaluation", "current-account", "payments/limit-service"]),
        ("payment-execution", "Payment Execution", "Hạch toán và gửi lệnh ra kênh thanh toán", "thực thi thanh toán, hoàn tiền, trạng thái lệnh", ["position-keeping", "ach-operations", "swift-gateway", "notification-hub"]),
        ("ach-operations", "ACH Fulfillment", "Kết nối chuyển mạch chuyển tiền nhanh trong nước", "chuyển nhanh, liên ngân hàng, chuyển mạch, VietQR", []),
        ("swift-gateway", "Correspondent Bank", "Gửi nhận điện quốc tế qua ngân hàng đại lý", "SWIFT, ISO 20022, chuyển tiền quốc tế", ["aml-screening"]),
        ("limit-service", "Payment Order", "Hạn mức chuyển tiền theo ngày và theo kênh", "hạn mức chuyển tiền, hạn mức ngày", []),
        ("payment-initiation", "Payment Initiation", "Nhận yêu cầu thanh toán từ bên thứ ba qua Open API", "open api, bên thứ ba, khởi tạo thanh toán", ["payment-order", "customer-agreement"]),
        ("direct-debit-mandate", "Direct Debit Mandate", "Ủy quyền trích nợ tự động của khách hàng", "ủy quyền trích nợ, đăng ký trích nợ tự động", ["party-directory", "current-account"]),
        ("direct-debit", "Direct Debit", "Thu hóa đơn và trích nợ tự động theo ủy quyền", "trích nợ tự động, thanh toán hóa đơn, điện nước", ["direct-debit-mandate", "payment-order"]),
        ("remittance", "Remittances", "Kiều hối: nhận và chi trả tiền từ nước ngoài", "kiều hối, nhận tiền từ nước ngoài", ["swift-gateway", "aml-screening", "current-account"]),
        ("cheque-processing", "Cheque Processing", "Nhờ thu và thanh toán séc", "séc, nhờ thu séc", ["current-account", "position-keeping"]),
        ("cash-management", "Cash Management & Account Services", "Quản lý dòng tiền, chi lương và gom vốn cho doanh nghiệp", "quản lý dòng tiền, chi lương, gom vốn", ["corporate-current-account", "payment-order"]),
    ]),
    "trade": ("Tài trợ thương mại và nguồn vốn", "group", [
        ("letter-of-credit", "Letter of Credit", "Phát hành, thông báo và thanh toán thư tín dụng", "LC, thư tín dụng, bộ chứng từ", ["swift-gateway", "corporate-loan", "aml-screening"]),
        ("bank-guarantee", "Bank Guarantee", "Phát hành và quản lý vòng đời bảo lãnh ngân hàng", "bảo lãnh, thư bảo lãnh, bảo lãnh dự thầu", ["corporate-loan"]),
        ("fx-trading", "Currency Exchange", "Mua bán ngoại tệ với khách hàng và cân trạng thái", "mua bán ngoại tệ, FX, trạng thái ngoại hối", ["market-data", "position-keeping"]),
        ("factoring", "Factoring", "Bao thanh toán khoản phải thu", "bao thanh toán, khoản phải thu", ["corporate-loan", "legal-entity-directory"]),
        ("corporate-treasury", "Corporate Treasury", "Quản lý thanh khoản và nguồn vốn của ngân hàng", "thanh khoản, nguồn vốn, liên ngân hàng treasury", ["market-data", "financial-accounting"]),
    ]),
    "risk": ("Rủi ro và tuân thủ", "restricted", [
        ("fraud-evaluation", "Fraud Evaluation", "Chấm điểm gian lận giao dịch theo thời gian thực", "gian lận, chấm điểm giao dịch, fraud", ["party-directory"]),
        ("aml-screening", "Regulatory Compliance", "Sàng lọc danh sách cấm vận và phòng chống rửa tiền", "AML, rửa tiền, cấm vận, sàng lọc", ["party-directory"]),
        ("credit-rating", "Customer Credit Rating", "Xếp hạng tín dụng nội bộ và tra cứu CIC", "xếp hạng tín dụng, CIC, điểm tín dụng", ["party-directory"]),
        ("fraud-diagnosis", "Fraud Diagnosis", "Phân tích dấu hiệu gian lận sau giao dịch", "điều tra dấu hiệu gian lận, phân tích gian lận", ["fraud-evaluation", "position-keeping"]),
        ("fraud-resolution", "Fraud Resolution", "Xử lý vụ gian lận đã xác nhận và khắc phục", "xử lý vụ gian lận, khắc phục gian lận", ["fraud-diagnosis", "notification-hub"]),
        ("exposure-limit", "Limit & Exposure Management", "Giới hạn rủi ro theo khách hàng, ngành và quốc gia", "giới hạn rủi ro, dư nợ tập trung", ["corporate-loan", "legal-entity-directory"]),
    ]),
    "finance": ("Kế toán và báo cáo", "group", [
        ("financial-accounting", "Financial Accounting", "Sổ cái tổng hợp và hạch toán cuối ngày", "sổ cái, GL, hạch toán cuối ngày, EOD", ["position-keeping"]),
        ("regulatory-reporting", "Regulatory Reporting", "Lập báo cáo thống kê gửi cơ quan quản lý", "báo cáo NHNN, báo cáo thống kê", ["financial-accounting", "credit-rating", "aml-screening"]),
        ("account-reconciliation", "Account Reconciliation", "Đối chiếu sổ cái với kênh thanh toán và tài khoản nostro", "đối soát, đối chiếu, nostro", ["position-keeping", "ach-operations", "swift-gateway"]),
        ("customer-tax", "Customer Tax Handling", "Khấu trừ và kê khai thuế trên thu nhập của khách hàng", "thuế, khấu trừ thuế", ["financial-accounting", "party-directory"]),
    ]),
    "wealth": ("Đầu tư", "group", [
        ("consumer-investments", "Consumer Investments", "Mua bán chứng chỉ quỹ và trái phiếu cho khách cá nhân", "đầu tư cá nhân, chứng chỉ quỹ, trái phiếu", ["suitability-check", "market-order", "current-account"]),
        ("investment-portfolio", "Investment Portfolio Management", "Theo dõi và cân lại danh mục đầu tư", "danh mục đầu tư, tái cân bằng", ["securities-position", "market-data"]),
        ("market-order", "Market Order", "Tiếp nhận và chuyển lệnh mua bán chứng khoán", "lệnh chứng khoán, đặt lệnh", ["securities-position"]),
        ("suitability-check", "Suitability Checking", "Đánh giá khẩu vị rủi ro trước khi bán sản phẩm đầu tư", "khẩu vị rủi ro, đánh giá phù hợp", ["party-directory"]),
        ("securities-position", "Securities Position Keeping", "Số dư và biến động chứng khoán của khách hàng", "số dư chứng khoán, lưu ký", []),
    ]),
    "operations": ("Vận hành và chứng từ", "group", [
        ("document-services", "Document Services", "Số hóa, phân loại và kiểm tra chứng từ", "chứng từ, số hóa, OCR", ["archive-services"]),
        ("archive-services", "Archive Services", "Lưu trữ hồ sơ theo thời hạn quy định", "lưu trữ hồ sơ, thời hạn lưu trữ", []),
        ("central-cash", "Branch Currency Distribution", "Điều chuyển tiền mặt giữa kho quỹ và chi nhánh", "kho quỹ, tiền mặt, điều quỹ", ["financial-accounting"]),
        ("internal-account", "Internal Bank Account", "Tài khoản nội bộ và tài khoản trung gian của ngân hàng", "tài khoản nội bộ, tài khoản trung gian", ["position-keeping", "financial-accounting"]),
    ]),
}

DOCS = {
    "payments": [("chuyen-tien.md", """# Chuyển tiền trong nước

## Luồng xử lý
Kênh gọi `POST /payment-order/initiate`. payment-order kiểm tra hạn mức ở payments/limit-service, xin điểm gian lận ở fraud-evaluation, rồi giao cho payment-execution. Lệnh nội bộ hạch toán ngay ở position-keeping, lệnh liên ngân hàng đi qua ach-operations.

## Mã lỗi
- `PAY-409`: trùng mã yêu cầu trong 24 giờ. Kênh phải tra trạng thái lệnh cũ, không gửi lại.
- `PAY-422`: vượt hạn mức ngày.
- `PAY-504`: chuyển mạch không trả lời. Lệnh ở trạng thái chờ đối soát, chưa được hoàn tiền.
""")],
    "deposits": [("phong-toa.md", """# Phong tỏa tài khoản

## Quy tắc
Phong tỏa một phần giữ lại số tiền chỉ định, phần còn lại vẫn dùng được. Phong tỏa toàn bộ chặn mọi giao dịch ghi nợ nhưng vẫn nhận ghi có.

## Mã lỗi
`ACC-423` nghĩa là tài khoản đang bị phong tỏa toàn bộ.
""")],
    "cards": [("cap-phep.md", """# Cấp phép giao dịch thẻ

## Luồng xử lý
card-authorization kiểm tra trạng thái thẻ, hạn mức và điểm gian lận. Tổng thời gian không quá 800 ms; fraud-evaluation quá 200 ms thì dùng luật dự phòng.

## Mã phản hồi
`51` là không đủ hạn mức, `59` là nghi ngờ gian lận.
""")],
    "lending": [("khoan-vay.md", """# Vòng đời khoản vay

## Các bước
Tiếp nhận hồ sơ, xếp hạng tín dụng, phê duyệt, ký hợp đồng, giải ngân vào current-account, thu nợ theo lịch.

## Trả nợ trước hạn
Phí trả nợ trước hạn lấy từ product-directory, không ghi cứng trong mã nguồn của từng loại khoản vay.
""")],
    "risk": [("nguong-gian-lan.md", """# Ngưỡng gian lận

## Quyết định theo điểm
Dưới 60 cho qua, từ 60 đến 84 yêu cầu xác thực thêm, từ 85 thì chặn. Đây là số liệu giả cho demo.
""")],
}

# Quy tắc và số liệu đều là giả, soạn cho demo
DOCS["cards"] += [("tra-soat-the.md", """# Tra soát giao dịch thẻ

## Nơi tiếp nhận
Mọi yêu cầu tra soát giao dịch thẻ do cards/card-case giữ hồ sơ, dù khách gửi từ kênh nào.

## Điều kiện tiếp nhận
- Chỉ nhận giao dịch đã hạch toán. Giao dịch còn chờ hạch toán trả `CASE-425`.
- Thời hạn là 60 ngày kể từ ngày lập sao kê có giao dịch đó, tính cả ngày thứ 60. Quá hạn trả `CASE-410`.
- Mỗi giao dịch chỉ có một hồ sơ đang mở. Gửi trùng trả `CASE-409` kèm mã hồ sơ đang có.

## Trạng thái hồ sơ
`TIEP_NHAN`, `DANG_XU_LY`, `CHAP_THUAN`, `TU_CHOI`. Hai trạng thái đầu là đang mở.

## Nghi gian lận
Lý do `KHONG_NHAN_RA_GIAO_DICH` thì hồ sơ phải gắn cờ `nghiGianLan = true` để team rủi ro lọc ra xử lý.
"""), ("sao-ke-the.md", """# Sao kê và số tiền tối thiểu

## Cách tính
Số tiền tối thiểu là 5% dư nợ sao kê, không thấp hơn 100.000 đồng, và không vượt quá dư nợ sao kê.

## Giao dịch đang tra soát
Trừ các giao dịch có hồ sơ tra soát đang mở ra khỏi dư nợ sao kê trước khi tính số tiền tối thiểu. Hồ sơ bị từ chối thì khoản đó được tính lại từ kỳ sao kê sau.
""")]
DOCS["sales"] = [("khieu-nai.md", """# Khiếu nại của khách hàng

## Phạm vi
servicing-case nhận khiếu nại về chuyển tiền, tài khoản và chất lượng dịch vụ. Khiếu nại về giao dịch thẻ không tạo ở đây mà chuyển sang cards/card-case.
""")]
DOCS["channels"] = [("quy-uoc-bff.md", """# Quy ước của lớp BFF

## Mã lỗi
BFF chuyển nguyên mã lỗi nghiệp vụ của service phía sau cho app, không đổi sang mã khác.

## Quyền sở hữu
Trước khi gọi service phía sau, BFF kiểm tra thẻ hoặc tài khoản thuộc về khách đang đăng nhập. Không đúng chủ thì trả `CH-403` và không gọi tiếp.
""")]
DOCS["deposits"] += [("lenh-dinh-ky.md", """# Lệnh chuyển tiền định kỳ

## Ngày chạy
Tháng không có ngày đã đặt thì chạy vào ngày cuối tháng. Trùng ngày nghỉ thì chạy vào ngày làm việc kế tiếp.

## Khi không đủ tiền
Thử lại tối đa 2 lần trong ngày. Vẫn không đủ thì bỏ qua kỳ đó, ghi `STO-402` và thông báo cho khách.
""")]
DOCS["payments"] += [("trich-no-tu-dong.md", """# Trích nợ tự động

## Quy tắc
Chỉ trích khi ủy quyền ở direct-debit-mandate còn hiệu lực và số tiền không vượt mức trần khách đã đặt. Ủy quyền hết hiệu lực trả `DD-410`, vượt trần trả `DD-422`.
""")]

NOT_CLONED = {"swift-gateway", "regulatory-reporting"}  # có trong catalog nhưng chưa clone


def slug(s):
    return "-".join(re.findall(r"[a-z0-9]+", s.lower()))


def q(s):
    return json.dumps(s, ensure_ascii=False)  # chuỗi JSON cũng là YAML hợp lệ


def write(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")


def git(repo, *args):
    subprocess.run(["git", "-C", str(repo), "-c", "user.name=demo", "-c", "user.email=demo@example.local",
                    "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", *args],
                   check=True, capture_output=True)


def make_repo(path, remote, files):
    for name, text in files.items():
        write(path / name, text)
    git(path, "init", "-q", "-b", "develop")
    git(path, "remote", "add", "origin", remote)
    git(path, "add", "-A")
    git(path, "commit", "-q", "-m", "khoi tao repo gia")


def main():
    for d in ("packs", "ws"):
        shutil.rmtree(HERE / d, ignore_errors=True)

    owner = {}
    for team, (_, _, repos) in TEAMS.items():
        for r in repos:
            if r[1] not in DOMAINS:
                raise SystemExit(f"{team}/{r[0]}: '{r[1]}' không phải service domain của BIAN 9.0")
            owner.setdefault(r[0], []).append(team)

    def api(team, target):
        if "/" in target:
            t, name = target.split("/")
        else:
            if len(owner[target]) != 1:
                raise SystemExit(f"{target} có ở nhiều team, hãy ghi dạng team/repo")
            t, name = owner[target][0], target
        if t not in owner[name]:
            raise SystemExit(f"không có repo {target}")
        return f"{name}-api" if t == team else f"{t}/{name}-api"

    total = 0
    for team, (title, visibility, repos) in TEAMS.items():
        pack = HERE / "packs" / team
        write(pack / "team.yaml", f"team: {team}\ntitle: {q(title)}\nvisibility: {visibility}\n"
              f"source_url: https://{GIT}/{team}/knowledge/blob/main\n")
        write(pack / "catalog" / "system.yaml", "".join(
            f"---\napiVersion: backstage.io/v1alpha1\nkind: System\nmetadata:\n  name: {slug(dom)}\n  description: {q('BIAN: ' + dom)}\n"
            f"spec:\n  owner: {team}-team\n  domain: {slug(area)}\n" for area, dom in sorted({DOMAINS[r[1]] for r in repos})))
        for name, text in DOCS.get(team, []):
            write(pack / "docs" / name, text)

        for name, sd, desc, keywords, uses in repos:
            total += 1
            web = name in ("retail-mobile-app", "corporate-portal")
            build = "npm ci && npm test" if web else "mvn -q verify"
            provides = [] if web else [f"{name}-api"]
            consumes = [api(team, u) for u in uses]
            write(pack / "catalog" / f"{name}.yaml", f"""apiVersion: backstage.io/v1alpha1
kind: Component
metadata:
  name: {name}
  description: {q(f"{desc} (BIAN: {sd})")}
  annotations:
    system-map.local/remote: https://{GIT}/{team}/{name}.git
    system-map.local/default-branch: develop
    system-map.local/keywords: {q(keywords)}
    system-map.local/build: {q(build)}
    system-map.local/verified-at: "2026-12-28"
spec:
  type: {"website" if web else "service"}
  lifecycle: production
  owner: {team}-team
  system: {slug(DOMAINS[sd][1])}
  providesApis: {q(provides)}
  consumesApis: {q(consumes)}
""")
            if name in NOT_CLONED:
                continue
            files = {"README.md": f"# {name}\n\n{desc}.\n\nService domain BIAN: {sd}. Repo giả cho demo.\n"}
            if web:
                files["src/main.ts"] = f"// ma nguon gia cua {name}\n"
            else:
                files["src/Sample.java"] = f"// ma nguon gia cua {name}\n"
                files["openapi.yaml"] = (f"openapi: 3.0.3\ninfo: {{title: {name}-api, version: 1.0.0}}\npaths:\n"
                                         f"  /{name}/initiate:\n    post: {{responses: {{'200': {{description: OK}}}}}}\n"
                                         f"  /{name}/{{id}}/retrieve:\n    get: {{responses: {{'200': {{description: OK}}}}}}\n")
            make_repo(HERE / "ws" / team / name, f"git@{GIT}:{team}/{name}.git", files)

    # Bẫy: trùng tên thư mục nhưng là bản fork, remote khác
    make_repo(HERE / "ws" / "ca-nhan" / "payment-order", f"git@{GIT}:ca-nhan/payment-order.git",
              {"README.md": "# payment-order (ban fork)\n", "src/Sample.java": "// ban fork, khong duoc sua\n"})

    write(HERE / "config.yaml", "packs:\n" + "".join(f"  - {q(str(HERE / 'packs' / t))}\n" for t in TEAMS)
          + "workspace_roots:\n" + "".join(f"  - {q(str(HERE / 'ws' / t))}\n" for t in [*TEAMS, "ca-nhan"])
          + f"cache: {q(str(HERE / '.cache'))}\n")
    write(HERE / ".mcp.json", json.dumps({"mcpServers": {"system-map-bian": {
        "command": str(HERE.parent / "bin" / "system-map"),
        "args": ["serve", "-config", str(HERE / "config.yaml")]}}}, indent=2) + "\n")
    used = {}  # bảng đối chiếu cho người đọc
    for team, (_, _, repos) in TEAMS.items():
        for r in repos:
            used.setdefault(r[1], []).append(f"{team}/{r[0]}")
    lines = ["# Đối chiếu với BIAN Service Domain Landscape 9.0", "",
             f"{total} repo, phủ {len(used)} trên {len(DOMAINS)} service domain của các mảng đã chép trong `bian_v9.py`. "
             "File này do `tao_demo.py` sinh ra.", ""]
    for area, doms in LANDSCAPE.items():
        lines += [f"## {area}", "", "| Business domain | Service domain | Repo |", "| --- | --- | --- |"]
        for dom, sds in doms.items():
            for sd in sds.split("|"):
                if sd in used:
                    lines.append(f"| {dom} | {sd}{' (BIAN 14.0: ' + V14[sd] + ')' if sd in V14 else ''} | {', '.join(used[sd])} |")
        lines.append("")
    write(HERE / "BIAN.md", "\n".join(lines))
    print(f"{len(TEAMS)} team, {total} repo trong catalog, {total - len(NOT_CLONED)} repo đã clone giả, 1 bản fork")


if __name__ == "__main__":
    main()
