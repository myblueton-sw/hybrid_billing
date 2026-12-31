import type { Locale } from "../shared/types";
import { text } from "../shared/copy";
import { planningScreens } from "../planning/registry";

export const modes = ["msp", "single_enterprise", "group", "personal"] as const;
export type Profile = (typeof modes)[number];
export type Translator = (en: string, ko: string, ar: string) => string;
export type Money = {
  Cost: number;
  Prior: number;
  Charge: number;
  Margin: number;
  Budget: number;
  Transfer: number;
};
export type Unit = { ID: string; Name: string; Division: string };
export type Row = Money &
  Unit & {
    Services: number;
    Contracts: number;
    Document: string;
    Status: string;
    Manager: string;
    Rate: number;
  };
export type Line = Money & {
  ID: string;
  Name: string;
  Provider: string;
  Owner: string;
  Account: string;
  Contract: string;
};
type Point = { Month: string; Days: number; Cost: number };
type Bucket = { Cost: number; Records: number };
type Buckets = Record<string, Bucket>;
type Usage = {
  ServiceProviderName: string;
  ServiceName: string;
  SkuId: string;
  ConsumedQuantity: number;
  ConsumedUnit: string;
  BilledCost: number;
};
export type Account = Line & {
  Customer: string;
  Service: string;
  Reference: string;
  Version: string;
  Facts: (Usage & {
    ServiceCategory: string;
    ResourceId: string;
    Tags: Record<string, string> | null;
  })[];
};
export const clearScope = {
  provider: "",
  account: "",
  customer: "",
  business: "",
};
export type TraceAccount = {
  Account: string;
  Provider: string;
  Service: string;
  Source: string;
  Beneficiary: string;
  Previous: string;
  Version: string;
  Reference: string;
  PriorSourceCost: number | null;
  PriorCost: number;
  Cost: number;
  Share: number;
  Percent: number;
  PriorPercent: number;
  RateEffect: number;
  Arrived: boolean;
  Departed: boolean;
  Facts: (Account["Facts"][number] & {
    PriorQuantity: number | null;
    PriorBilled: number | null;
    UsageEffect: number | null;
  })[] | null;
};
export type View = {
  Trace?: {
    PreviousMonth: string;
    Prior: number;
    Allocation: number;
    Usage: number;
    Other: number;
    Current: number;
    PriorShare: number;
    Share: number;
    RateEffect: number;
    Arrivals: number;
    Departures: number;
    Moves: number;
    Matched: number;
    Unmatched: number;
    Accounts?: TraceAccount[];
  };
  Directory?: import("./PortfolioDirectory").Directory;
  Applied?: Record<string, import("./PortfolioDirectory").Policy>;
  Managed?: Record<string, boolean>;
  Internal?: {Phase: "preview" | "pending" | "approved"; Digest?: string; Approved?: string};
  Saved?: {Revision: number; Views: import("./PortfolioInternal").SavedScope[] | null};
  Policy?: string;
  Overrides?: Record<string, string>;
  ContractRates?: Record<string, number>;
  Evidence?: Record<string, {
    Linked: string; Tag: string; Product: string; Unit: string;
    Used: number; SharedUnits: number; Direct: number; Shared: number;
    Rate: number; Manual: boolean; Scope?: string; Method?: string;
  }>;
  Basis?: { Accounts: number; Source?: number };
  SourceAccounts?: Record<string, string>;
  Locked?: boolean;
  Supplemental?: Pick<Account, "Provider" | "Account" | "Name">[];
  Choices?: Pick<
    Account,
    "Provider" | "Name" | "Account" | "Service" | "Customer" | "Owner"
  >[];
  Whole: Money;
  WholeCustomers: number;
  WholeAccounts: number;
  Tenant: string;
  Version: string;
  Phase: string;
  Split: boolean;
  Final: boolean;
  Published: boolean;
  Training: boolean;
  Adjustments: number;
  PortalCount: number;
  InvoiceCount: number;
  Invoices?: TrainingInvoice[];
  InvoiceIndex?: InvoiceRow[];
  Checked: string;
  Collected: string;
  SettledAt: string;
  IssuedAt: string;
  AccountCount: number;
  Filtered: Money;
  CanInquire: boolean;
  Accounts: Account[] | null;
  Other:
    | {
        Provider: string;
        Account: string;
        Name: string;
        Version: string;
        Usage: number;
        Estimate: number;
        Unit: string;
      }[]
    | null;
  Analysis: {
    History: Point[];
    Breakdown?: Record<string, Record<string, number[]>>;
    Forecast: Point;
    PreviousForecast: number | null;
    AI: number;
    Unattributed: number;
    Categories: Buckets;
    TagStatus: Buckets;
    Untagged: Buckets;
    Tags: Record<string, Buckets>;
    Usage: Record<string, Usage>;
    GPU: (Usage & { Allocation?: string; ResourceId: string; Purpose: string })[];
  };
  Profile: Profile;
  Role: string;
  Month: string;
  Revision: number;
  Total: number;
  Matches: number;
  Page: number;
  Size: number;
  Summary: Money;
  States: Record<string, number>;
  Units: Unit[] | null;
  Rows: Row[];
  Providers: Line[] | null;
  Assignments: Line[] | null;
  Detail: Row | null;
  Lines: Line[] | null;
};
export const tr =
  (l: Locale): Translator =>
  (a, b, c) =>
    text(l, a, b, c);
export function portfolioProfile(
  user: string,
  params: URLSearchParams,
): Profile {
  if (user !== "sample-admin") return "single_enterprise";
  return modes.find((x) => x === params.get("portfolio")) ?? "msp";
}
export function costSearchTerms(profile: Profile, id: string, operator = false) {
  const internal = profile === "single_enterprise" || profile === "group";
  if (id === "B03" && (operator || !internal)) return "showback 쇼백";
  if (internal && id === "B08" && !operator) return "showback 쇼백";
  if (internal && id === "I01") return "chargeback 차지백";
  return "";
}

export const menus: Record<Profile, string[]> = {
  msp: ["U01", "U04", "O04", "O03", "S03", "S04", "B03", "B08", "I01", "R01"],
  single_enterprise: ["U01", "O01", "B03", "S04", "B08", "I01", "R01", "M01"],
  group: ["U01", "O04", "S04", "B03", "B08", "I01", "R01"],
  personal: ["U01", "S01", "S04", "I01", "R01"],
};
export const paths = Object.fromEntries(
  planningScreens.map((x) => [x.id, x.path]),
);
export function chargeLabel(t: Translator, phase: string, scoped = false) {
  if (phase === "issued") return scoped
    ? t("Matching charges", "조회 청구액", "الرسوم المطابقة")
    : t("Charges", "청구액", "الرسوم");
  return scoped
    ? t("Calculated charges in scope", "계산된 청구액 (선택 범위)", "الرسوم المحسوبة ضمن النطاق")
    : t("Calculated charges", "계산된 청구액", "الرسوم المحسوبة");
}

export function portfolioCost(t: Translator, d: View) {
  if (d.Profile !== "msp") return t("Cost", "비용", "التكلفة");
  return d.SourceAccounts
    ? t("Allocated cost", "배분 원가", "التكلفة الموزعة")
    : t("Supplier cost", "공급 원가", "تكلفة المزوّد");
}

export function labels(p: Profile, t: Translator): Record<string, string> {
  const m = p === "msp",
    e = p === "single_enterprise",
    g = p === "group";
  return {
    msp: "MSP",
    single_enterprise: t("Enterprise", "기업", "مؤسسة"),
    group: t("Group", "그룹사", "مجموعة"),
    personal: t("Personal", "개인", "شخصي"),
    U01: t("Home", "홈", "الرئيسية"),
    U04: t("Needs attention", "처리할 고객", "عملاء للمتابعة"),
    O04: m
      ? t("Customers", "고객", "العملاء")
      : t("Affiliates", "계열사", "الشركات التابعة"),
    O03: t("Contracts", "계약", "العقود"),
    O01: t("Organization & budgets", "조직 및 예산", "الهيكل والميزانيات"),
    B03: m
      ? t("Cost allocation", "비용 배분", "توزيع التكاليف")
      : g
        ? t("Cost allocation policies", "비용 배분 정책", "سياسات توزيع التكاليف")
        : t("Service mapping", "서비스 매핑", "ربط الخدمات"),
    S01: t("My accounts", "내 계정", "حساباتي"),
    S03: t("Automatic collection", "자동 수집", "الجمع التلقائي"),
    open: t("Not settled", "정산 전", "لم تتم التسوية"),
    settled: t("Settled", "정산 확정", "تمت التسوية"),
    empty: t("No charges", "청구 대상 없음", "لا رسوم"),
    S04: t("Cost explorer", "비용 탐색기", "مستكشف التكاليف"),
    B08: m
      ? t("Monthly settlement", "월 정산", "التسوية الشهرية")
      : e
        ? t("Costs by team", "팀별 비용", "التكاليف حسب الفريق")
        : t("Costs by affiliate", "계열사별 비용", "تكاليف الشركات التابعة"),
    I01: m
      ? t("Invoices", "청구서", "الفواتير")
      : e || g
        ? t("Internal cost statements", "내부 부담 명세서", "كشوف التكاليف الداخلية")
        : t("Statements", "비용 명세서", "كشوف التكلفة"),
    R01: t("Cost analysis", "비용 분석", "تحليل التكلفة"),
    M01: t("My permissions", "내 조회 권한", "صلاحياتي"),
    mapping: t("Check mapping", "매핑 확인", "مراجعة الربط"),
    contract: t("Check contract", "계약 확인", "مراجعة العقد"),
    review: t("Cost surge", "비용 급증", "ارتفاع التكلفة"),
    ready: t("Ready for review", "정산 검토", "جاهز للمراجعة"),
    issued: t("Issued", "발행 완료", "صدرت"),
    unbudgeted: t("No budget", "예산 미설정", "دون ميزانية"),
    normal: t("Within budget", "예산 이내", "ضمن الميزانية"),
    over: t("Over budget", "예산 초과", "تجاوز الميزانية"),
    Intelligence: t("AI & research", "AI연구본부", "الذكاء الاصطناعي والبحث"),
    Financial: t("Financial services", "금융서비스본부", "الخدمات المالية"),
    Infrastructure: t("Infrastructure", "인프라본부", "البنية التحتية"),
    Industrial: t("Manufacturing", "생산기술본부", "التصنيع"),
    Business: t("Business", "사업본부", "قطاع الأعمال"),
    Engineering: t("Engineering", "기술본부", "قطاع التقنية"),
    Experience: t("Experience", "고객경험본부", "قطاع تجربة العملاء"),
    Operations: t("Operations", "운영본부", "قطاع العمليات"),
    all: t("Company-wide", "전사", "المؤسسة بالكامل"),
    division: t("Division reader", "본부 조회", "قراءة القطاع"),
    team: t("Team reader", "팀 조회", "قراءة الفريق"),
  };
}
export const periods = ["2025-11", "2025-12", "2026-01", "2026-02"];
export function monthOf(params: URLSearchParams) {
  return periods.find((m) => m === params.get("cycle-month")) ?? "2026-02";
}
export function address(
  l: Locale,
  p: Profile,
  params: URLSearchParams,
  screen: string,
  changes: Record<string, string> = {},
  keep = false,
) {
  const q = new URLSearchParams({
    lang: l,
    portfolio: p,
    "cycle-month": monthOf(params),
  });
  for (const k of [
    "area",
    ...Object.keys(clearScope),
    ...(screen === "R01" ? ["analysis"] : screen === "U01" ? ["plot"] : []),
    ...(keep
      ? [
          "q",
          "state",
          "manager",
          "sort",
          "page",
          "unit",
          "group",
          "keyword",
          "contract",
          "invoice-state",
          "invoice-page",
        ]
      : []),
  ]) {
    const v = params.get(k);
    if (v) q.set(k, v);
  }
  for (const [k, v] of Object.entries(changes)) {
    if (v) q.set(k, v);
    else q.delete(k);
  }
  if (p === "msp" && q.has("area")) {
    q.set("customer", q.get("area")!);
    q.delete("area");
  }
  if(p==="msp" && params.get("practice")==="1" && changes.practice!==""){
    q.set("practice","1");
    q.set("returnMonth",monthOf(q));
  }
  return "#" + paths[screen] + "?" + q;
}
export type Panel = {
  t: Translator;
  names: Record<string, string>;
  data: View;
  screen: string;
  params: URLSearchParams;
  href: (
    id: string,
    changes?: Record<string, string>,
    keep?: boolean,
  ) => string;
};
export const directory = (p: Profile) =>
  p === "single_enterprise" ? "O01" : p === "personal" ? "S01" : "O04";
export function format(n: number) {
  const a = Math.abs(n);
  return (
    (n < 0 ? "−" : "") +
    Math.trunc(a / 100).toLocaleString("en-US") +
    "." +
    String(a % 100).padStart(2, "0")
  );
}

export const portfolioHeaders = (csrf: string) => ({
  "X-HB-Client": "console",
  "X-CSRF-Token": csrf,
  "Content-Type": "application/json",
});

export type TrainingInvoice = {
  Month: string;
  Customer: string;
  Contract: string;
  Account: string;
  Service: string;
  Number: string;
  Original: string;
  Digest: string;
  Reason: string;
  Base: number;
  Total: number;
  Delta: number;
  Pending: boolean;
};

export type InvoiceRow = Pick<
  TrainingInvoice,
  | "Customer"
  | "Account"
  | "Contract"
  | "Number"
  | "Original"
  | "Service"
  | "Pending"
  | "Base"
  | "Total"
> & {
  Provider: string;
  Name: string;
  Manager: string;
  Client: string;
  Cost: number;
};

export function invoiceForLine(d: View, line: Line) {
  const matches = d.Invoices?.filter((v) =>
    v.Month === d.Month && v.Customer === d.Detail?.ID && v.Customer === line.Owner &&
    v.Account === line.Account && v.Contract === line.Contract &&
    v.Service === line.ID && v.Total === line.Charge && !!v.Number && !!v.Digest
  );
  return matches?.length === 1 ? matches[0] : undefined;
}

export function inspectionParams() {
  return new URLSearchParams(window.location.hash.split("?")[1]);
}

export function updateInspection(changes: Record<string, string | undefined>) {
  const url = new URL(window.location.href);
  const scope = inspectionParams();
  for (const [name, value] of Object.entries(changes)) {
    if (value) scope.set(name, value);
    else scope.delete(name);
  }
  url.hash = url.hash.split("?")[0] + "?" + scope;
  history.replaceState(history.state, "", url);
}

export function policyState(rule:{From:string;Through:string},month:string,t:Translator){
  if(month<rule.From)return t("Not started","적용 예정","لم تبدأ");
  if(month>rule.Through)return t("Ended","적용 종료","منتهية");
  return t("Applies this month","기준 월 적용","سارية هذا الشهر");
}
