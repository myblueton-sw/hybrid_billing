import {Reconcile,ReconcileTabs} from "./MSPOperations";
import { RecurringInvoices, useReceiptFilters } from "./RecurringInvoices";
import "./portfolio-cost-summary.css";
import {DirectoryManager} from "./PortfolioDirectory";
import {UnitDetail} from "./PortfolioUnitDetail";
import { Fragment, useEffect, useState } from "react";
import { RefreshButton } from "../shared/controls/Button";
import type { Locale } from "../shared/types";
import {
  address,
  format,
  labels,
  menus,
  modes,
  monthOf,
  periods,
  tr,
  type Panel,
  type Profile,
  type View,
} from "./portfolio-model";
import { PortfolioTable, PortfolioDetails, OrgMapping } from "./PortfolioTable";
import "./portfolio.css";
import { Summary, Access } from "./PortfolioFacts";
import "./portfolio-pages.css";
import { PortfolioOverview } from "./PortfolioOverview";
import { InternalSummary, ScopeViews } from "./PortfolioInternal";
import { PortfolioMulti } from "./PortfolioMulti";
import { PortfolioFilters } from "./PortfolioFilters";
import { chargeLabel, clearScope, portfolioCost } from "./portfolio-model";
import { Sources } from "./PortfolioSources";
import { InvoiceFilters, SplitInvoices } from "./SplitInvoices";
import { Command, CloseMonth, InvoiceQuestion } from "./PortfolioFlow";
import { Measures } from "./PortfolioWorkspace";
import "./portfolio-workspace.css";
import { CostAnalysis } from "./PortfolioAnalysis";

type Props = {
  l: Locale;
  profile: Profile;
  params: URLSearchParams;
  screen: string;
  csrf: string;
  admin: boolean;
  operation?: string;
};
import { portfolioQuery } from "./portfolio-query";
const endpoint = "/api/v1/demo/focus-schedule/query";
import { portfolioHeaders } from "./portfolio-model";
export function Portfolio({ l, profile, screen, params, csrf, admin,operation }: Props) {
  const t = tr(l),
    names = labels(profile, t);
  const [snapshot, setSnapshot] = useState<{
    request: string;
    refresh: number;
    data: View;
  }>();
  const data = snapshot?.data;
  const [error, setError] = useState("");
  const [refresh, load] = useState(0);
  const month = monthOf(params);
  const reconcile=operation==="S06";
  const href = (
    id: string,
    changes: Record<string, string> = {},
    keep = false,
  ) => {
    if(operation && (id===screen||reconcile&&id==="S06") && changes.view===undefined) {
      return address(l,profile,params,operation,reconcile?{...changes,view:params.get("view")!}:changes,keep);
    }
    return address(l, profile, params, id, changes, keep);
  };
  const allowed = menus[profile].includes(screen);
  const groupPolicies = profile === "group" && screen === "B03";
  const query = new URLSearchParams({ profile, month });
  for (const k of ["q", "manager", "sort", "state", "page", "area", "unit"]) {
    const v = params.get(k);
    if (v) query.set(k === "area" ? "scope" : k === "unit" ? "id" : k, v);
  }
  if (
    screen === "O04" &&
    profile === "msp" &&
    month !== periods[0] &&
    !query.has("sort")
  )
    query.set("sort", "growth");
  if (
    query.get("sort") === "priority" ||
    (month === periods[0] && query.get("sort") === "growth")
  )
    query.delete("sort");
  if (profile === "msp") query.delete("scope");
  const internal = profile === "single_enterprise" || profile === "group";
  if ((!query.has("id") || internal) && screen !== "M01") {
    query.set("slice", "1");
    for (const k of Object.keys(clearScope)) {
      const v =
        params.get(k) ||
        (k === "customer" && profile === "msp" ? params.get("area") : "");
      if (v && (k !== "customer" || profile === "msp"))
        query.set(k === "business" ? "service" : k, v);
    }
  }
  if (screen === "I01" && profile === "msp") query.set("state", "issued");
  if (screen === "U04" && !params.has("state")) query.set("state", "review");
  const invoiceList = screen === "I01" && profile === "msp" && !query.has("id");
  const [legacy, setLegacy] = useState("");
  if (invoiceList && (reconcile||legacy !== month)) {
    for (const k of ["q", "manager", "page", "sort"]) query.delete(k);
    query.set("documents", "1");
  }
  const sources =
    screen === "S04" ||
    screen === "S03" ||
    (screen === "B03" && profile === "msp");
  if (sources) query.set("sources", "1");
  if (groupPolicies) {
    for (const key of ["id", "scope", "provider", "account", "service", "q", "manager", "sort", "state", "page"]) query.delete(key);
  }
  const request = endpoint + "?" + query;
  const receiptFilters = useReceiptFilters(JSON.stringify([csrf, request, operation, params.get("view")]));
  useEffect(() => {
    if (!allowed) return;
    const ac = new AbortController();

    setError("");
    let timer: number | undefined;
    const read = async (attempt: number) => {
      try {
        const res = await fetch(request, {
          headers: portfolioHeaders(csrf),
          cache: "no-store",
          signal: ac.signal,
          redirect: "error",
        });
        if (ac.signal.aborted) return;
        if (res.status === 202) {
          if (attempt >= 60) throw new Error("pending");
          timer = window.setTimeout(() => void read(attempt + 1), 2000);
          return;
        }
        if (!res.ok) throw new Error(String(res.status));
        const v = portfolioQuery(await res.json());
        if (v.Month !== month || v.Profile !== profile)
          throw new Error("scope");
        if (
          !ac.signal.aborted &&
          !reconcile && query.has("documents") &&
          v.Phase === "issued" &&
          !v.Split
        ) {
          setLegacy(month);
          return;
        }
        if (!ac.signal.aborted) setSnapshot({ request, refresh, data: v });
      } catch (e) {
        if (!ac.signal.aborted) setError(e instanceof Error ? e.message : "unavailable");
      }
    };
    void read(0);
    return () => {
      ac.abort();
      window.clearTimeout(timer);
    };
  }, [request, csrf, refresh, month, profile, allowed]);
  const directoryPage = profile==="group" ? "O04" : "O01";
  const section = params.get("manage");
  const mode = groupPolicies && (section==="catalog" || section==="meter" || section==="split") ? section : profile==="group"&&screen==="O04"&&params.get("manage")==="org"?"org":undefined;
  const manage = mode==="org" ? "unit" : groupPolicies ? "policy" : screen===directoryPage && internal && data?.Directory && !data.Detail ? params.get("manage") : "";
  const pending = snapshot?.request !== request || snapshot.refresh !== refresh;
  const p: Panel | undefined = data
    ? { t, data, screen, params, names, href }
    : undefined;
  const flow = p ? { ...p, csrf, reload: () => load((x) => x + 1) } : undefined;
  const area = query.get("scope") ?? "";
  const provider = sources && params.get("provider");
  const providerName =
    provider &&
    (data?.Choices?.find((x) => x.Provider === provider)?.Name ??
      data?.Other?.find((x) => x.Provider === provider)?.Name);
  const divisions = [
    ...new Set(data?.Units?.map((x) => x.Division).filter(Boolean)),
  ];
  const update = (changes: Record<string, string>) => {
    location.hash = href(screen, changes);
  };
  const basisAmounts = data?.Basis && <>
    {data.Basis.Source != null && (
      <span>{t("Monthly source cost", "월 전체 원가", "إجمالي تكلفة المصدر للشهر")}
        {" "}<bdi dir="ltr">{format(data.Basis.Source)} USD</bdi>
      </span>
   )}
    <span>{t("Billing accounts in scope", "선택 범위 청구 계정", "حسابات الفوترة في النطاق")}
      {" "}<bdi dir="ltr">{data.Basis.Accounts}</bdi>
    </span>
    <span>{t("Assigned cost in scope", "선택 범위 귀속 원가", "التكلفة المخصصة للنطاق")}
      {" "}<bdi dir="ltr">{format((data.Detail ?? data.Summary).Cost)} USD</bdi>
    </span>
  </>;
  const main = screen === "U01";
  const e = profile === "single_enterprise",
    m = profile === "msp";
  return (
    <div id="content" data-workspace-page={screen} className="pf-wrap">
      <section
        className="pf pf-workspace"
        data-profile={profile}
        data-menu-page={screen}
      >
        <div className="pf-top">
          <div className="pf-heading">
            {" "}
            <h1>
              {reconcile?t("MSP reconciliation","MSP 대사","مطابقة MSP"):operation==="B01"?t("Shared costs","공통 비용","التكاليف المشتركة"):operation==="U02"?t("Month close","월 마감","الإقفال الشهري"):groupPolicies?t("Group allocations","그룹 비용 배분","توزيع تكاليف المجموعة"):main
                ? {
                    msp: t(
                      "Customer billing overview",
                      "고객 청구 현황",
                      "نظرة عامة على فوترة العملاء",
                    ),
                    single_enterprise: t(
                      "Organization spend",
                      "조직별 비용 현황",
                      "إنفاق المؤسسة",
                    ),
                    group: t(
                      "Group overview",
                      "그룹 비용 현황",
                      "تكاليف المجموعة",
                    ),
                    personal: t(
                      "My service costs",
                      "내 서비스 비용",
                      "تكاليف خدماتي",
                    ),
                  }[profile]
                : providerName
                  ? providerName + " · " + names[screen]
                  : names[screen]}
            </h1>
            {!admin && data && (
              <small>
                {names[data.Role]}
                {data.Units?.length === 1 ? " · " + data.Units[0].Name : ""}
              </small>
            )}
            {admin && data?.Tenant && flow && (
              <div className="pf-tenant">
                <strong>{data.Tenant}</strong>
                <Command
                  p={flow}
                  label={t("Switch tenant", "테넌트 전환", "تبديل المستأجر")}
                  action="switch"
                  onComplete={() => {
                    const target = href("U01", { area: "", ...clearScope });
                    if (location.hash === target) flow.reload();
                    else location.hash = target;
                  }}
                >
                  <span>
                    {t(
                      "Switch demo tenant",
                      "데모 테넌트 전환",
                      "تبديل المستأجر التجريبي",
                    )}{" "}
                    · {data.Tenant} →{" "}
                    {data.Tenant === "Mirae" ? "Hanul" : "Mirae"}
                  </span>
                  <small>
                    {t(
                      "Applies to this session. Customer allocations and invoices are kept separately.",
                      "이 로그인 세션에 적용됩니다. 고객 배분과 청구서는 테넌트별로 관리됩니다.",
                      "ينطبق على الجلسة الحالية. التوزيعات والفواتير منفصلة لكل مستأجر.",
                    )}
                  </small>
                </Command>
              </div>
            )}
            {admin && !data?.Tenant && !main && (
              <small>
                {t(
                  "Multi-service sample",
                  "멀티 서비스 데모",
                  "عينة متعددة الخدمات",
                )}
              </small>
            )}
            {data?.Basis && !error && !pending && allowed && (
              <div className="pf-basis">
                <details>
                  <summary>{t("Cost basis", "집계 기준", "أساس التكلفة")}</summary>
                  <div className="pf-tools">{basisAmounts}</div>
                  <p>{t(
                    "Scheduled FOCUS billed costs. Usage-only records and estimates are excluded. Profiles simulate different assignments of the same costs and quantities. List searches narrow the rows only.",
                    "자동 수집한 FOCUS 청구 비용에서 사용량 전용 자료와 추정액을 제외했습니다. 각 이용 유형은 같은 원가와 수량을 다르게 배분한 데모입니다. 목록 검색은 표시할 행만 좁힙니다.",
                    "تكاليف الفوترة المجمّعة تلقائيًا من FOCUS، باستثناء بيانات الاستخدام وحدها والتقديرات. يعرض كل نمط توزيعًا تجريبيًا مختلفًا للتكاليف والكميات نفسها. يقتصر بحث القائمة على الصفوف المعروضة."
                  )}</p>
                  {profile === "group" && <p>{t(
                    "Each row includes only direct assignments. Subunits count once in the total.",
                    "각 행은 직접 귀속 원가이며 하위 조직은 합계에 한 번만 포함됩니다.",
                    "يعرض كل صف التخصيص المباشر وتُحتسب كل وحدة فرعية مرة واحدة في المجموع."
                  )}</p>}
                  {internal && <p>{t(
                    "Internal shares are included in cost. This source requires separate approval. Earlier demo approvals have not been carried over.",
                    "내부 부담액은 원가에 포함됩니다. 이 원본은 별도 승인이 필요하며 이전 데모 승인 내역은 승계하지 않습니다.",
                    "التكلفة تشمل الحصص الداخلية. يتطلب هذا المصدر اعتمادًا منفصلًا ولا تنتقل إليه اعتمادات البيانات التجريبية السابقة."
                  )}</p>}
                </details>
              </div>
            )}
          </div>
          <div className="pf-tools">
            {admin && (
              <label className="pf-type">
                {t("Workspace type", "이용 유형", "نوع مساحة العمل")}
                <select
                  value={profile}
                  data-profile-picker=""
                  onChange={(ev) => {
                    location.hash = address(
                      l,
                      ev.target.value as Profile,
                      params,
                      "U01",
                      { area: "", ...clearScope },
                    );
                  }}
                >
                  {modes.map((x) => (
                    <option key={x} value={x}>
                      {names[x]}
                    </option>
                  ))}
                </select>
              </label>
            )}
            {m && area && (
              <a href={href(screen, { area: "" })}>
                {area} · {t("All customers", "전체 고객 보기", "كل العملاء")}
              </a>
            )}
            {!manage && internal && data?.Units && data.Units.length > 1 &&
              <PortfolioMulti field="area" t={t} label={e ? t("Organization", "조직", "المؤسسة") : t("Affiliate or team", "계열사·조직", "الشركة أو الوحدة")}
                value={area} options={new Map<string,string>([
                  ...(e ? divisions.map(d => [d,names[d] ?? d] as const) : []),
                  ...data.Units.map(u=>[u.ID,(e ? (names[u.Division] ?? u.Division)+" / ":u.Division==="Mirae Group"?"":u.Division+" / ")+u.Name+" · "+u.ID] as const),
                ])} change={area=>update({area})} />}
            {!internal && !!data?.Units && data.Units.length > 1 && (
              <label>
                {t("Account", "계정", "الحساب")}
                <select
                  data-area=""
                  value={area}
                  onChange={(ev) => update({ area: ev.target.value })}
                >
                  <option value="">
                    {t("All in scope", "조회 범위 전체", "الكل ضمن النطاق")}
                  </option>
                  {data.Units.map((u) => (
                    <option value={u.ID} key={u.ID}>
                      {u.Name}
                    </option>
                  ))}
                </select>
              </label>
            )}
            <label>
              {t("Month", "기준 월", "الشهر")}
              <select
                dir="ltr"
                data-month-picker=""
                value={month}
                onChange={(ev) => {
                  location.hash = href(
                    screen,
                    {
                      "cycle-month": ev.target.value,
                      ...(mode ? { manage: mode, affiliate: params.get("affiliate") ?? "" } : {}),
                      page: "",
                      state: "",
                      sort:
                        params.get("sort") === "growth"
                          ? ""
                          : (params.get("sort") ?? ""),
                    },
                    true,
                  );
                }}
              >
                {periods.map((m) => (
                  <option key={m}>{m}</option>
                ))}
              </select>
            </label>
            {m && !reconcile && invoiceList && admin && data?.Tenant==="Mirae" && <RecurringInvoices month={month} l={l} csrf={csrf} reload={()=>load(x=>x+1)}/>}
            <RefreshButton size="compact" onClick={() => load((x) => x + 1)}>
              {t("Refresh", "새로 고침", "تحديث")}
            </RefreshButton>
          </div>
        </div>
        {reconcile && flow && <ReconcileTabs p={flow}/>}
        {reconcile && flow && !error && <PortfolioFilters {...flow} screen="S06" pending={pending}/>}
        {!reconcile && !manage && allowed &&
          !error &&
          flow &&
          data &&
          screen !== "M01" &&
          ((invoiceList && data.Split) ||
          (m && screen === "I01" && data.Detail && !!data.Invoices?.length) ? (
            <InvoiceFilters p={flow} />
          ) : (
            !data.Detail && <PortfolioFilters {...flow} pending={pending} />
          ))}
        <Fragment key={params.toString()}>
          {error || !allowed ? (
            <div role="alert">
              {!allowed || error === "403"
                ? t(
                    "This view is outside your scope.",
                    "현재 권한으로 조회할 수 없는 범위입니다.",
                    "هذا العرض خارج نطاق صلاحياتك.",
                  )
                : m && error === "503" ? t("Check all four collection months, then refresh.", "자동 수집에서 4개월치 원본이 모두 준비됐는지 확인한 뒤 새로 고침하세요.", "تحقق من اكتمال جمع الأشهر الأربعة ثم حدّث الصفحة.") : t(
                    "Could not load data. Refresh to retry.",
                    "불러오지 못했습니다. 새로 고침으로 다시 시도하세요.",
                    "تعذّر التحميل. حدّث الصفحة لإعادة المحاولة.",
                  )}{" "}
              {m && error==="503" && <a href={"#/onboarding?schedule=1&lang="+l}>{names.S03}</a>}
              <a href={href("U01", { area: "", ...clearScope })}>{names.U01}</a>
            </div>
          ) : pending || !data || !p || !flow ? (
            <p role="status">
              {t("Loading…", "불러오는 중…", "جارٍ التحميل…")}
            </p>
          ) : reconcile ? (
            <Reconcile filters={receiptFilters} p={flow} l={l} csrf={csrf}/>
          ) : data.Directory && (manage==="unit"||manage==="group"||manage==="policy") ? (
            <DirectoryManager key={data.Directory.Revision+manage+mode+month} mode={mode} p={flow} book={data.Directory} kind={manage}/>
          ) : groupPolicies ? (
            <p>
              {t("Policy management requires administrator access.", "비용 배분 정책 관리는 관리자 권한이 필요합니다.", "تتطلب إدارة السياسات صلاحيات المسؤول.")}{" "}
              <a href={href("B08")}>{names.B08}</a>
            </p>
          ) : internal && data.Detail && (screen==="B08"||screen==="I01") ? (
            <UnitDetail {...flow}/>
          ) : invoiceList && data.Split ? (
            <SplitInvoices
              {...flow}
              key={data.Version + month + params.toString()}
            />
          ) : data.Detail ? (
            <>
              {internal && <InternalSummary {...flow} />}
              {m && screen === "I01" && data.Invoices?.length ? (
                <SplitInvoices
                  {...flow}
                  key={
                    data.Version + data.Detail.ID + month + params.toString()
                  }
                />
              ) : (
                <>
                  <PortfolioDetails {...p} />
                  {m && screen === "I01" && <InvoiceQuestion {...flow} />}
                </>
              )}
            </>
          ) : (
            <>
              {data.Directory && [directoryPage,"B03","B08","I01"].includes(screen) && (
                <div className="pf-tools">
                  {screen===directoryPage && <a href={href(directoryPage,{manage:"unit",area:"",...clearScope})}>{e?t("Manage teams","조직 관리","إدارة الفرق"):t("Manage affiliates","계열사 관리","إدارة الشركات التابعة")}</a>}
                  {screen===directoryPage && <a href={href(directoryPage,{manage:"group",area:"",...clearScope})}>{t("Service groups","서비스 그룹","مجموعات الخدمات")}</a>}
                  {profile==="group"&&<a href={href("O04",{manage:"org",area:"",...clearScope})}>{t("Organization tree","조직도","الهيكل التنظيمي")}</a>}
                  {profile==="group"&&data.Directory.Inputs&&<a href={href("B03",{manage:"split",area:"",...clearScope})}>{t("Product allocation","제품·서비스 배분","توزيع المنتجات والخدمات")}</a>}
                  <a href={href(e ? directoryPage : "B03",{manage:"policy",area:"",...clearScope})}>{t("Manage cost allocation policies","비용 배분 정책 관리","إدارة سياسات توزيع التكاليف")}</a>
                </div>
              )}
              {internal && screen !== "M01" && <ScopeViews {...flow} />}
              {internal && <InternalSummary {...flow} />}
              {data.Matches !== 1 && (!internal || screen === "B03") && ["B08", "I01", "B03"].includes(screen) &&
                !sources &&
                !(screen === "B03" && e) &&
                !(m && screen === "I01") && (
                  <Measures
                    items={
                      m
                        ? [
                            [
                              chargeLabel(t, data.Phase, ["customer", "provider", "account", "business", "manager", "state", "q"].some(k => params.get(k))),
                              data.Filtered.Charge,
                              "USD",
                            ],
                            [
                              portfolioCost(t, data),
                              data.Filtered.Cost,
                              "USD",
                            ],
                            [
                              t("Margin", "마진", "الهامش"),
                              data.Filtered.Margin,
                              "USD",
                            ],
                            [
                              t("Customers", "고객 수", "العملاء"),
                              data.Matches,
                              "count",
                            ],
                          ]
                        : [
                            [
                              t("Cost in scope", "조회 원가", "تكلفة النطاق"),
                              data.Filtered.Cost,
                              "USD",
                            ],
                            [
                              data.Basis
                                ? data.Rows.length !== data.Matches && data.Total !== data.Matches
                                  ? t("Allocations before list filters", "목록 필터 전 배분 항목", "التوزيعات قبل تصفية القائمة")
                                  : t("Allocations", "배분 항목", "التوزيعات")
                                : data.Rows.length !== data.Matches &&
                              data.Total !== data.Matches
                                ? t(
                                    "Accounts before list filters",
                                    "목록 필터 전 계정",
                                    "الحسابات قبل تصفية القائمة",
                                  )
                                : t(
                                    "Billing accounts",
                                    "청구 계정",
                                    "حسابات الفوترة",
                                  ),
                              data.Rows.length === data.Matches
                                ? data.Rows.reduce(
                                    (total, r) => total + r.Services,
                                    0,
                                  )
                                : data.AccountCount,
                              "count",
                            ],
                            profile === "group"
                              ? [
                                  t(
                                    "Internal share",
                                    "내부 부담액",
                                    "الحصة الداخلية",
                                  ),
                                  data.Filtered.Transfer,
                                  "USD",
                                ]
                              : [
                                  t("Budget", "예산", "الميزانية"),
                                  data.Filtered.Budget,
                                  "USD",
                                ],
                            [
                              t("Matches", "조회 건수", "النتائج"),
                              data.Matches,
                              "count",
                            ],
                          ]
                    }
                  />
                )}
              {m && screen === "B08" && <CloseMonth {...flow} />}
              {!main &&
                !(m && data.Matches === 1 && ["O03", "O04"].includes(screen)) &&
                !sources &&
                screen !== "R01" &&
                !["I01", "B08"].includes(screen) &&
                !(screen === "B03" && !e) && <Summary {...p} />}
              {main ? (
                <PortfolioOverview {...p} />
              ) : screen === "M01" ? (
                <Access {...p} />
              ) : screen === "R01" ? (
                <CostAnalysis {...p} />
              ) : sources ? (
                <Sources key={screen + params.toString()} {...flow} />
              ) : screen === "I01" && m && data.Phase !== "issued" && !data.Invoices?.length ? (
                <section className="pf-list">
                  <h2>
                    {t(
                      "No invoices issued this month",
                      "이달에 발행한 청구서가 없습니다",
                      "لم تصدر فواتير هذا الشهر",
                    )}
                  </h2>
                  <a href={href("B08", { area: "" })}>
                    {names.B08} › {names[data.Phase]}
                  </a>
                </section>
              ) : screen === "B03" && e ? (
                <OrgMapping
                  {...p}
                  csrf={csrf}
                  reload={() => load((x) => x + 1)}
                />
              ) : (
                <PortfolioTable {...p} />
              )}
            </>
          )}
        </Fragment>
      </section>
    </div>
  );
}
