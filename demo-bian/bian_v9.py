"""Service domain theo sơ đồ chính thức "BIAN Service Domain Landscape version 9.0" (Value Chain View):
https://bian.org/wp-content/uploads/2024/12/BIAN-Service-Landscape-V9_0-Value-Chain-View.pdf

Chỉ chép các mảng nghiệp vụ mà bộ demo dùng tới. tao_demo.py từ chối tên không có ở đây.
"""
LANDSCAPE = {
    "Channels": {
        "Information Providers": "Public Reference Data Management|Financial Instrument Reference Data Management|Financial Market Research|Financial Market Analysis|Market Information Management|Market Data Switch Operation|Information Provider Operation",
        "Cross Channel": "Customer Workbench|Contact Handler|Contact Routing|Session Dialogue|Customer Profile|Party Authentication|Customer Access Entitlement|Transaction Authorization|Channel Activity History",
        "Channel Specific": "ATM Network Operations|Branch Location Operations|Advanced Voice Services Operations|E-Branch Operations|Financial Gateway|Card Terminal Administration|Card Terminal Operation",
        "Servicing": "Contact Center Operations|Point of Service|Interactive Help|Servicing Issue|Servicing Event History",
        "Distribution": "Product Inventory Distribution|Branch Currency Distribution|Correspondence",
    },
    "Customers": {
        "Party Reference": "Legal Entity Directory|Party Reference Data Directory|Location Data Management",
        "Investment Services": "Consumer Investments|eTrading Workbench|Investment Portfolio Planning|Investment Portfolio Analysis|Investment Portfolio Management",
        "Relationship Management": "Customer Relationship Management|Customer Behavioral Insights|Customer Credit Rating|Customer Agreement|Sales Product Agreement|Customer Product and Service Eligibility|Customer Proposition|Customer Event History|Customer Products and Services",
        "Sales": "Customer Campaign Execution|Lead/Opportunity Management|Prospect Campaign Execution|Party Lifecycle Management|Product Sales Support|Product Expert Sales Support|Product Matching|Customer Offer|Special Pricing Conditions",
        "Customer Care": "Servicing Mandate|Servicing Order|Customer Case Management|Customer Case|Card Case",
    },
    "Products": {
        "Market Operations": "Trading Book Oversight|Trade Confirmation Matching|Securities Delivery & Receipt Management|Trade/Price Reporting|Credit Risk Operations|Securities Fails Processing|Financial Instrument Valuation|Corporate Events",
        "Corporate Finance": "ECM/DCM|Private Placement|Public Offering|Unit Trust Administration|Hedge Fund Administration|Mutual Fund Administration",
        "Loans & Deposits": "Loan|Corporate Loan|Corporate Lease|Leasing Item Administration|Syndicated Loan|Fiduciary Agreement|Underwriting|Standing Order|Consumer Loan|Mortgage Loan|Merchandising Loan|Leasing|Deposit Account|Savings Account|Corporate Deposits",
        "Cards": "Credit Card|Card Authorization|Card Capture|Card Billing & Payments|Credit Card Transaction|Merchant Relations|Card Network Participant Facility|Merchant Acquiring Facility|Credit Card Position Keeping|Credit Card Transaction Execution",
        "Market Trading": "Traded Position Management|Market Order|Market Order Execution|Dealer Workbench|Suitability Checking|Quote Management|Market Making|Program Trading|Stock Lending/Repos",
        "Trade Banking": "Trade Finance|Bank Guarantee|Letter of Credit|Bank Drafts & Travelers Checks",
        "Corporate Banking": "Corporate Current Account|Cash Management & Account Services|Corporate Trust Services|Credit Facility|Project Finance|Account Balance Sweeping|Virtual Account|Direct Debit Mandate|Direct Debit|Cheque Lock Box|Factoring|Notional Pooling|Employee Payment Services",
        "Consumer Banking": "Current Account|Brokered Product|Service Product|Sales Product|Trust Services|Payment Initiation|Currency Exchange|Remittances",
    },
    "Operations": {
        "Clearing & Settlement": "Settlement Obligation Management|Order Allocation|Correspondent Bank Data Management|Counterparty Administration|Correspondent Bank|Card Financial Settlement|Cheque Processing|ACH Fulfillment|Transaction Engine|Payment Order|Payment Execution|Card Clearing|Card eCommerce Gateway",
        "Custody, Collateral & Documents": "Custody Administration|Collateral Allocation Management|Collateral Asset Administration|Account Recovery|Document Services|Collections|Document Library|Archive Services|Investment Account",
        "Accounting Services": "Position Keeping|Customer Position|Accounts Receivable|Financial Accounting|Reward Points Account|Fraud Diagnosis|Customer Tax Handling|Commissions|Fraud Evaluation|Account Reconciliation|Securities Position Keeping",
        "Operational Services": "Customer Billing|Disbursement|Open Item Management|Delinquent Account Handling|Card Collections|Internal Bank Account|Product Combination|Reward Points Awards & Redemption|Issued Device Administration|Issued Device Tracking|Card Transaction Switch",
    },
    "Finance & Risk Management": {
        "Group Treasury": "Corporate Treasury|Corporate Treasury Analysis|Bank Portfolio Administration|Bank Portfolio Analysis|Asset Securitization",
        "Market Risk": "Credit/Margin Management|Gap Analysis|Limit & Exposure Management|Position Management|Economic Capital",
        "Credit Risk": "Credit Management|Counterparty Risk|Fraud Resolution",
        "Compliance": "Regulatory & Legal Authority|Regulatory Compliance|Regulatory Reporting|Guideline Compliance|Compliance Reporting",
    },
    "Business Development": {
        "Product Management": "Product Portfolio|Product Design|Production Release|Product Deployment|Discount Pricing|Product Quality Assurance|Product Training|Case Root Cause Analysis|Product Directory",
    },
}
# service domain -> (business area, business domain)
DOMAINS = {sd: (area, dom) for area, doms in LANDSCAPE.items() for dom, sds in doms.items() for sd in sds.split("|")}

# Ghi chú phát hành BIAN 14.0 (02/2026), mục 4.2 và 4.3: tên có trong bộ demo mà nay đã đổi hoặc hết hiệu lực
V14 = {
    "Payment Initiation": "đổi tên thành Payment Order Initiation",
    "Payment Order": "hết hiệu lực, sẽ thay bằng Payment Confirmation",
    "Payment Execution": "hết hiệu lực, sẽ thay bằng Payment Settlement",
}
