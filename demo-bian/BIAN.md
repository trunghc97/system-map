# Đối chiếu với BIAN Service Domain Landscape 9.0

91 repo, phủ 86 trên 206 service domain của các mảng đã chép trong `bian_v9.py`. File này do `tao_demo.py` sinh ra.

## Channels

| Business domain | Service domain | Repo |
| --- | --- | --- |
| Information Providers | Market Information Management | product/market-data |
| Cross Channel | Party Authentication | channels/party-authentication |
| Cross Channel | Customer Access Entitlement | channels/access-entitlement |
| Cross Channel | Transaction Authorization | channels/transaction-authorization |
| Channel Specific | ATM Network Operations | channels/atm-network |
| Channel Specific | Branch Location Operations | channels/branch-teller |
| Channel Specific | E-Branch Operations | channels/retail-mobile-app, channels/retail-bff, channels/corporate-portal |
| Servicing | Contact Center Operations | channels/contact-center |
| Distribution | Branch Currency Distribution | operations/central-cash |
| Distribution | Correspondence | channels/notification-hub |

## Customers

| Business domain | Service domain | Repo |
| --- | --- | --- |
| Party Reference | Legal Entity Directory | party/legal-entity-directory |
| Party Reference | Party Reference Data Directory | party/party-directory |
| Investment Services | Consumer Investments | wealth/consumer-investments |
| Investment Services | Investment Portfolio Management | wealth/investment-portfolio |
| Relationship Management | Customer Relationship Management | party/customer-relationship |
| Relationship Management | Customer Credit Rating | risk/credit-rating |
| Relationship Management | Customer Agreement | party/customer-agreement |
| Relationship Management | Customer Product and Service Eligibility | party/customer-eligibility |
| Relationship Management | Customer Event History | party/customer-event-history |
| Sales | Customer Campaign Execution | sales/campaign-execution |
| Sales | Lead/Opportunity Management | sales/lead-opportunity |
| Sales | Party Lifecycle Management | party/party-lifecycle |
| Sales | Customer Offer | sales/customer-offer |
| Customer Care | Servicing Order | sales/servicing-order |
| Customer Care | Customer Case Management | sales/servicing-case |
| Customer Care | Card Case | cards/card-case |

## Products

| Business domain | Service domain | Repo |
| --- | --- | --- |
| Loans & Deposits | Corporate Loan | lending/corporate-loan |
| Loans & Deposits | Syndicated Loan | lending/syndicated-loan |
| Loans & Deposits | Underwriting | lending/loan-underwriting |
| Loans & Deposits | Standing Order | deposits/standing-order |
| Loans & Deposits | Consumer Loan | lending/consumer-loan |
| Loans & Deposits | Mortgage Loan | lending/mortgage-loan |
| Loans & Deposits | Leasing | lending/leasing |
| Loans & Deposits | Deposit Account | deposits/term-deposit |
| Loans & Deposits | Savings Account | deposits/savings-account |
| Cards | Credit Card | cards/credit-card, cards/limit-service |
| Cards | Card Authorization | cards/card-authorization |
| Cards | Card Billing & Payments | cards/card-billing |
| Cards | Merchant Acquiring Facility | cards/merchant-acquiring |
| Market Trading | Market Order | wealth/market-order |
| Market Trading | Suitability Checking | wealth/suitability-check |
| Trade Banking | Bank Guarantee | trade/bank-guarantee |
| Trade Banking | Letter of Credit | trade/letter-of-credit |
| Corporate Banking | Corporate Current Account | deposits/corporate-current-account |
| Corporate Banking | Cash Management & Account Services | payments/cash-management |
| Corporate Banking | Virtual Account | deposits/virtual-account |
| Corporate Banking | Direct Debit Mandate | payments/direct-debit-mandate |
| Corporate Banking | Direct Debit | payments/direct-debit |
| Corporate Banking | Factoring | trade/factoring |
| Consumer Banking | Current Account | deposits/current-account |
| Consumer Banking | Payment Initiation (BIAN 14.0: đổi tên thành Payment Order Initiation) | payments/payment-initiation |
| Consumer Banking | Currency Exchange | trade/fx-trading |
| Consumer Banking | Remittances | payments/remittance |

## Operations

| Business domain | Service domain | Repo |
| --- | --- | --- |
| Clearing & Settlement | Correspondent Bank | payments/swift-gateway |
| Clearing & Settlement | Cheque Processing | payments/cheque-processing |
| Clearing & Settlement | ACH Fulfillment | payments/ach-operations |
| Clearing & Settlement | Payment Order (BIAN 14.0: hết hiệu lực, sẽ thay bằng Payment Confirmation) | payments/payment-order, payments/limit-service |
| Clearing & Settlement | Payment Execution (BIAN 14.0: hết hiệu lực, sẽ thay bằng Payment Settlement) | payments/payment-execution |
| Clearing & Settlement | Card Clearing | cards/card-clearing |
| Clearing & Settlement | Card eCommerce Gateway | cards/card-ecommerce-gateway |
| Custody, Collateral & Documents | Collateral Asset Administration | lending/collateral-management |
| Custody, Collateral & Documents | Account Recovery | lending/account-recovery |
| Custody, Collateral & Documents | Document Services | operations/document-services |
| Custody, Collateral & Documents | Archive Services | operations/archive-services |
| Accounting Services | Position Keeping | deposits/position-keeping |
| Accounting Services | Customer Position | deposits/customer-position |
| Accounting Services | Financial Accounting | finance/financial-accounting |
| Accounting Services | Reward Points Account | cards/reward-points |
| Accounting Services | Fraud Diagnosis | risk/fraud-diagnosis |
| Accounting Services | Customer Tax Handling | finance/customer-tax |
| Accounting Services | Fraud Evaluation | risk/fraud-evaluation |
| Accounting Services | Account Reconciliation | finance/account-reconciliation |
| Accounting Services | Securities Position Keeping | wealth/securities-position |
| Operational Services | Disbursement | lending/loan-disbursement |
| Operational Services | Delinquent Account Handling | lending/delinquent-account |
| Operational Services | Card Collections | cards/card-collections |
| Operational Services | Internal Bank Account | operations/internal-account |
| Operational Services | Issued Device Administration | cards/card-device |
| Operational Services | Card Transaction Switch | cards/card-switch |

## Finance & Risk Management

| Business domain | Service domain | Repo |
| --- | --- | --- |
| Group Treasury | Corporate Treasury | trade/corporate-treasury |
| Market Risk | Limit & Exposure Management | risk/exposure-limit |
| Credit Risk | Fraud Resolution | risk/fraud-resolution |
| Compliance | Regulatory Compliance | risk/aml-screening |
| Compliance | Regulatory Reporting | finance/regulatory-reporting |

## Business Development

| Business domain | Service domain | Repo |
| --- | --- | --- |
| Product Management | Discount Pricing | product/discount-pricing |
| Product Management | Product Directory | product/product-directory, product/interest-rate |
