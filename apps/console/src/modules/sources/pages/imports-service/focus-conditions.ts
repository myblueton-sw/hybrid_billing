import type { Locale } from "../../../../shared/types";
import { text } from "../../../../shared/copy";
const names: Record<string, [string, string, string]> = {
  AggregationLevelCurrencyDifferences: [
    "Different currencies by aggregation level",
    "집계 수준별 통화 차이",
    "اختلاف العملة حسب مستوى التجميع",
  ],
  BillingAndPaymentCurrencyDifferences: [
    "Payment currency differs from billing currency",
    "청구 통화와 결제 통화가 다름",
    "اختلاف عملتي الفوترة والدفع",
  ],
  CapacityReservations: ["Capacity reservations", "용량 예약", "حجوزات السعة"],
  CommitmentDiscounts: ["Commitment discounts", "약정 할인", "خصومات الالتزام"],
  CommitmentPrograms: ["Commitment programs", "약정 프로그램", "برامج الالتزام"],
  ConsumptionCurrency: ["Consumption currency such as provider credits", "공급사 전용 크레딧 등으로 가격 표시", "عملة استهلاك مثل أرصدة المزوّد"],
  ContractCommitments: ["Contract commitments", "계약상 약정", "الالتزامات التعاقدية"],
  MultipleBillingAccountTypes: ["Multiple billing account types", "여러 청구 계정 유형", "أنواع متعددة لحساب الفوترة"],
  MultiplePricingCategories: ["Multiple pricing categories", "여러 요금 유형", "فئات تسعير متعددة"],
  MultipleSubAccountTypes: ["Multiple subaccount types", "여러 하위 계정 유형", "أنواع متعددة للحساب الفرعي"],
  PartialUpfrontPayments: ["Partial upfront payments", "일부 선결제", "دفعات مقدمة جزئية"],
  PayableInvoices: ["Payable invoices", "지급 대상 청구서", "فواتير واجبة الدفع"],
  PricingAndBillingCurrencyDifferences: [
    "Pricing currency differs from billing currency",
    "요금 통화와 청구 통화가 다름",
    "اختلاف عملتي التسعير والفوترة",
  ],
  ProvisionedResources: ["Provisioned resources", "프로비저닝된 리소스", "الموارد المخصصة"],
  PurchaseOrderNumbers: ["Purchase order numbers", "발주 번호", "أرقام أوامر الشراء"],
  Purchases: ["Purchases", "구매", "المشتريات"],
  QuantityTierPricing: ["Quantity tiers", "수량 구간별 요금", "شرائح الكمية"],
  Regions: ["Regions", "리전", "المناطق"],
  RequesterAttribution: ["Requester attribution", "요청자 식별", "تحديد مقدم الطلب"],
  ResourceTypeAssignment: ["Resource type assignment", "리소스 유형 지정", "تعيين نوع المورد"],
  SplitCostAllocation: ["Split cost allocation", "비용 분할 배분", "توزيع التكلفة المقسّمة"],
  SubAccounts: ["Subaccounts", "하위 계정", "الحسابات الفرعية"],
  Tags: ["Tags", "태그", "الوسوم"],
  UnitPricing: ["Unit pricing", "단가 기준 요금", "تسعير الوحدة"],
  UsageMeasurement: ["Usage measurement", "사용량 측정", "قياس الاستخدام"],
  AvailabilityZones: ["Availability zones", "가용 영역", "مناطق التوفر"],
};
export const conditionLabel = (l: Locale, key: string) => text(l, ...names[key]);
