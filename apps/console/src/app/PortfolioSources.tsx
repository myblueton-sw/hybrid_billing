import { CostSummary } from "./PortfolioCostSummary";
import { AllocationAmounts, CostEvidence } from "./PortfolioEvidence";
import { AccountCost } from "./PortfolioAccountCost";
import { Pricing } from "./PortfolioMeter";
import {inScope} from "./PortfolioMulti";
import { useState } from "react";
import { Button } from "../shared/controls/Button";
import { chargeLabel, portfolioCost, format, inspectionParams, updateInspection, type Account } from "./portfolio-model";
import { Lead, Ratio } from "./PortfolioFacts";
import { Grid, num, download } from "./PortfolioTable";
import { DetailButton, DetailDrawer, Measures } from "./PortfolioWorkspace";
import { Command, type FlowProps } from "./PortfolioFlow";

function Allocate({ p, r }: { p: FlowProps; r: Account }) {
  const { t, data: d } = p;
  const [owner, setOwner] = useState(r.Owner);
  const [contract, setContract] = useState(r.Contract);
  const [service, setService] = useState(r.Service);
  const match = d.Choices?.find((x) => x.Owner === owner);
  const duplicate = d.SourceAccounts && d.Choices?.some((x) =>
    x.Owner === owner && x.Account !== r.Account && d.SourceAccounts?.[x.Account] === d.SourceAccounts?.[r.Account]);
  const allowed = !duplicate &&
    !!match &&
    (owner !== r.Owner || contract !== r.Contract || service !== r.Service);
  return (
    <div className="pf-allocate">
      <label>
        {t("Customer ID", "고객 ID", "معرّف العميل")}
        <input
          data-assignee=""
          maxLength={5}
          value={owner}
          onChange={(e) => {
            const id = e.target.value.trim().toUpperCase();
            setOwner(id);
            setContract(id + "-01");
          }}
        />
        <small>
          {duplicate ? t("Already allocated in this account", "이 계정에 이미 배분된 고객입니다.", "له توزيع سابق في هذا الحساب") : match?.Customer ??
            t(
              "Enter an existing ID, e.g. C0002",
              "기존 고객 ID를 입력하세요. 예시 C0002",
              "أدخل معرّف عميل مثل C0002",
            )}
        </small>
      </label>
      <label>
        {t("Contract", "계약", "العقد")}
        <select
          disabled={!match}
          value={contract}
          onChange={(e) => setContract(e.target.value)}
        >
          {match &&
            Array.from({ length: 1 + (Number(owner.slice(1)) % 3) }, (_, i) => (
              <option key={i}>{owner + "-0" + (i + 1)}</option>
            ))}
        </select>
      </label>
      <label>
        {t("Business service", "업무 서비스", "خدمة الأعمال")}
        <select
          value={service}
          data-business=""
          onChange={(e) => setService(e.target.value)}
        >
          {["Commerce", "Analytics", "Platform", "Operations", "AI"].map(
            (v) => (
              <option key={v}>{v}</option>
            ),
          )}
        </select>
      </label>
      <Command
        p={p}
        action="map"
        disabled={!allowed}
        label={t("Change allocation", "배분 변경", "تغيير التوزيع")}
        fields={{
          Account: r.Account,
          Customer: owner,
          Contract: contract,
          Service: service,
        }}
      >
        <span>
          {d.Tenant} · {d.Month} · {r.Account}
        </span>
        <span>
          {r.Customer} · {r.Contract} · {r.Service}
        </span>
        <strong>
          → {match?.Customer} · {contract} · {service}
        </strong>
        <span>
          {t(
            "Cost stays the same. Charges are based on the selected contract.",
            "원가는 유지되며 선택한 계약에 따라 청구액을 계산합니다.",
            "تبقى التكلفة ويحدد العقد المحدد الرسوم.",
          )}
        </span>
      </Command>
    </div>
  );
}

function TraceLink({ p, r }: { p: FlowProps; r: Account }) {
  const { data: d, href, t } = p;
  if (d.Profile !== "group" && d.Profile !== "single_enterprise") return null;
  return (
    <div className="pf-tools">
      <a href={href("B08", { unit: r.Owner, area: r.Owner, account: r.Account, inspect: r.Account })}>
        {t("Trace allocation and responsibility", "배분 산식과 부담 주체 보기", "تتبّع التوزيع والجهة المتحملة")} ›
      </a>
      {d.Trace?.Arrivals === 1 && d.AccountCount === 1 && (
        <span>{t("Moved into this scope this month", "당월 편입된 계정입니다.", "دخل الحساب هذا النطاق هذا الشهر")}</span>
      )}
    </div>
  );
}

function RecordDetails({ p, r }: { p: FlowProps; r: Account }) {
  const { data: d, t, screen, href, names } = p;
  const internal = d.Profile === "group" || d.Profile === "single_enterprise";
  const items: [string, number, number?][] = [
    [internal ? t("Assigned cost", "귀속 원가", "التكلفة المخصصة") : portfolioCost(t, d), r.Cost, r.Prior],
  ];
  if (internal) {
    items.push(
      [t("Internal share", "내부 부담액", "الحصة الداخلية"), r.Transfer],
      [t("Remaining cost", "잔여 원가", "التكلفة المتبقية"), r.Cost - r.Transfer],
    );
  } else if (d.Profile === "msp") {
    items.push(
      [chargeLabel(t, d.Phase), r.Charge],
      [t("Margin", "마진", "الهامش"), r.Charge - r.Cost],
    );
  }
  return (
    <>
      {screen === "S03" ? <AllocationAmounts p={p} row={r} /> : <>
        <CostSummary p={p} items={items} />
        {(d.Profile === "msp" || d.Evidence?.[r.Account]) && (
          <details className="pf-evidence">
            <summary>{t("Calculation", "계산 내역", "تفاصيل الحساب")}</summary>
            <AllocationAmounts p={p} row={r} />
          </details>
        )}
      </>}
      <CostEvidence p={p} row={r}>
        <dl className="pf-attributes">
          <div><dt>FOCUS</dt><dd><bdi>{r.Version}</bdi></dd></div>
          <div><dt>{t("Receipt", "수집 근거", "مرجع الجمع")}</dt><dd><bdi>{r.Reference}</bdi></dd></div>
        </dl>
        {r.Facts.map((f, i) => (
          <div key={i} className="pf-fact">
            <strong>
              {f.ServiceName || r.Name} ·{" "}
              <bdi dir="ltr">{format(f.BilledCost)} USD</bdi>
            </strong>
            <small>
              {[
                f.ServiceCategory,
                f.SkuId,
                f.ResourceId,
                !d.Policy && f.ConsumedUnit &&
                  f.ConsumedQuantity.toLocaleString() + " " + f.ConsumedUnit,
              ]
                .filter(Boolean)
                .join(" · ")}
            </small>
            <small>
              {f.Tags === null
                ? t("Tags unavailable", "태그 정보 미제공", "الوسوم غير متاحة")
                : Object.entries(f.Tags)
                    .map(([k, v]) => k + "=" + v)
                    .join(" · ") || t("Untagged", "태그 없음", "بلا وسوم")}
            </small>
          </div>
        ))}
      </CostEvidence>
      <TraceLink p={p} r={r} />
      {d.Profile === "msp" && (
        <>
          <div className="pf-tools">
            {screen !== "B03" && (
              <a href={href("B03", {
                account: d.SourceAccounts?.[r.Account] ?? r.Account,
                area: "", customer: r.Owner, provider: r.Provider,
                business: r.Service, group: "accounts", inspect: r.Account,
              })}>
                {t("View allocation details", "배분 상세 보기", "عرض تكلفة هذا التوزيع")} ›
              </a>
            )}
            {screen === "B03" && <Pricing p={p} row={r} />}
            <a href={href("B08", { unit: r.Owner, area: "", inspect: r.Account, contract: r.Contract })}>{names.B08} ›</a>
          </div>
          {screen === "B03" && (d.Phase === "open" ? (
            <details className="pf-evidence">
              <summary>{t("Edit allocation", "배분 변경", "تعديل التوزيع")}</summary>
              <Allocate p={p} r={r} />
            </details>
          ) : (
            <small>{t("Settled month", "정산 확정 월", "تم تأكيد التسوية")}</small>
          ))}
        </>
      )}
    </>
  );
}
export function Sources(p: FlowProps) {
  const { data: d, t, screen, params, href, names } = p;
  const all = d.Accounts ?? [],
    other = d.Other ?? [];
  const map = screen === "B03",
    source = screen === "S03",
    m = d.Profile === "msp";
  const first = d.Analysis.History.length === 1;
  const provider = params.get("provider") ?? "";
  const customerFilter = params.get("customer") ?? "",
    text = params.get("keyword") ?? "",
    service = params.get("business") ?? "",
    accountID = params.get("account") ?? "";
  const [selectedID, setSelected] = useState(() => inspectionParams().get("inspect") ?? undefined);
  function pick(id?: string) {
    setSelected(id);
    updateInspection({ inspect: id });
  }
  const group = map
    ? params.get("group") === "customers"
      ? "customers"
      : params.get("group") === "services"
        ? "services"
        : accountID || params.get("group") === "accounts"
          ? "accounts"
          : "services"
    : "accounts";
  const providers = d.Providers ?? [];
  const item = providers.find((x) => x.ID === provider);
  const extras = new Map(
    (map ? [] : (d.Supplemental ?? [])).map((x) => [x.Provider, x.Name]),
  );
  const excluded = extras.get(provider);
  const base = d.Summary.Cost;
  const rows = all.filter((r) => inScope(provider,r.Provider));
  const search = text.toLowerCase().trim();
  const supplemental =
    map || service || customerFilter
      ? []
      : other.filter(
          (x) =>
            (inScope(accountID,x.Account)) &&
            (inScope(provider,x.Provider)) &&
            (!search ||
              [x.Account, x.Name, x.Provider, x.Version]
                .join(" ")
                .toLowerCase()
                .includes(search)),
        );
  const filtered = rows
    .filter(
      (r) =>
        (inScope(service,r.Service)) &&
        (!search ||
          [
            r.Account,
            d.SourceAccounts?.[r.Account],
            r.Provider,
            r.Customer,
            r.Owner,
            r.Service,
            r.Contract,
            r.Name,
            ...r.Facts.flatMap((f) => [f.ServiceName, f.SkuId, f.ResourceId]),
          ]
            .join(" ")
            .toLowerCase()
            .includes(search)),
    )
    .sort((a, b) => b.Cost - a.Cost);
  const costs = filtered.reduce((s, x) => s + x.Cost, 0);
  const direct = t("Direct cost", "직접 원가", "التكلفة المباشرة");
  const shared = t("Shared cost", "공통 비용", "التكلفة المشتركة");
  const directCost = filtered.reduce((s, x) => s + (d.Evidence?.[x.Account]?.Direct ?? 0), 0);
  const charges = filtered.reduce((s, x) => s + x.Charge, 0);
  const account = d.SourceAccounts ? t("Allocation ID", "배분 ID", "معرّف التوزيع") : t("Billing account", "청구 계정", "حساب الفوترة");
  const prov = t("Provider", "공급사", "المزوّد");
  const title = t("Business service", "업무 서비스", "خدمة الأعمال");
  const customer = t("Customer", "고객", "العميل");
  const cost = portfolioCost(t, d);
  const charge = t("Charges", "청구액", "الرسوم");
  const prior = t("Previous month", "전월", "الشهر السابق");
  const filterCount = [search, service, customerFilter, accountID].filter(
    Boolean,
  ).length;
  const active = filterCount > 0;
  const pct = active || provider.includes("|")
    ? t("Share of matches", "조회 원가 중 비중", "حصة التكلفة المطابقة")
    : item
      ? t("Share of provider cost", "공급사 내 비중", "حصة تكلفة المزوّد")
      : t("Share of total cost", "전체 원가 중 비중", "حصة إجمالي التكلفة");
  const notBilled = t(
    "Excluded from billing",
    "청구 제외",
    "مستبعد من الفوترة",
  );
  const onlyExtra = !!excluded || (!filtered.length && supplemental.length > 0);
  const overview = !provider && !map && !active;
  const totals = new Map<
    string,
    { label: string; count: number; cost: number; charge: number }
  >();
  if (map && group !== "accounts")
    for (const r of filtered) {
      const byService = group === "services";
      const id = byService ? r.Service : r.Owner;
      const v = totals.get(id) ?? {
        label: byService ? r.Service : r.Customer,
        count: 0,
        cost: 0,
        charge: 0,
      };
      v.count++;
      v.cost += r.Cost;
      v.charge += r.Charge;
      totals.set(id, v);
    }
  const aggregate = map && group !== "accounts";
  const size = 20;
  const [page, go] = useState(() => {
    if (!selectedID || aggregate || overview) return 0;
    return Math.max(0, Math.floor(filtered.findIndex(r => r.Account === selectedID) / size));
  });
  const start = page * size;
  const visible = filtered.slice(start, start + size);
  const lone = !aggregate && !overview && !onlyExtra && !supplemental.length && filtered.length === 1
    ? filtered[0] : undefined;
  const single = lone && !m && !d.SourceAccounts && !d.Policy && !d.Evidence?.[lone.Account] ? lone : undefined;
  const selected = lone ?? (!aggregate && !overview && visible.find((r) => r.Account === selectedID));
  const pageCount = Math.ceil(
    (aggregate ? totals.size : filtered.length) / size,
  );
  const providerRows = providers.map((x) => ({
    id: x.ID,
    cells: [
      <a href={href(screen, { provider: x.ID })}>{x.Name} ›</a>,
      numCount(all.filter((a) => a.Provider === x.ID).length),
      <Ratio value={x.Cost} total={base} />,
      num(x.Cost),
      num(first ? null : x.Prior),
      num(first ? null : x.Cost - x.Prior, true),
    ],
  }));
  function numCount(v: number) {
    return <bdi className="pf-num">{v.toLocaleString()}</bdi>;
  }
  const priorSum = filtered.reduce((v, r) => v + r.Prior, 0);
  const activeCost = filtered.length > 0 ? costs : 0;
  const hasParts = !!d.Policy && filtered.every(r => d.Evidence?.[r.Account] != null);
  const exportButton = (
    <Button
      blocked={!filtered.length}
      data-export=""
      onClick={() =>
        download(
          [
            prov,
            ...(d.Basis ? [t("Billing account", "청구 계정", "حساب الفوترة")] : []),
            account,
            title,
            customer,
            "ID",
            "Contract",
            "USD",
            ...(m ? [charge] : []),
            "Receipt",
          ],
          filtered.map((r) => [
            r.Name,
            ...(d.Basis ? [d.SourceAccounts?.[r.Account] ?? ""] : []),
            r.Account,
            r.Service,
            r.Customer,
            r.Owner,
            r.Contract,
            format(r.Cost),
            ...(m ? [format(r.Charge)] : []),
            r.Reference,
          ]),
          d.Tenant + "-" + d.Month + "-USD",
        )
      }
    >
      {t("Download CSV", "CSV 다운로드", "تنزيل CSV")}
    </Button>
  );
  const billingLabel = chargeLabel(t, d.Phase);
  const customers = new Set(filtered.map((x) => x.Owner)).size;
  const providersInScope = new Set(filtered.map((x) => x.Provider)).size;
  const badge = d.SourceAccounts ? t("Allocations", "배분 항목", "التوزيعات") : t("Accounts", "계정 수", "الحسابات");
  if (!source && !filtered.length && !supplemental.length && !overview)
    return <div className="pf-result" role="status">
      {t("No matching costs", "조회 조건에 맞는 원가가 없습니다.", "لا توجد تكاليف مطابقة")}
      <a href={href(screen, {provider:"",account:"",business:"",customer:"",keyword:"",area:""})}>{t("Reset filters","필터 초기화","إعادة ضبط عوامل التصفية")}</a>
    </div>;
  return (
    <>
      {!lone && !source && !onlyExtra && (
        <Measures
          items={
            map
              ? [
                  [
                    portfolioCost(t, d),
                    activeCost,
                    "USD",
                  ],
                  hasParts ? [shared, costs - directCost, "USD"] : [customer, customers, "count"],
                  [billingLabel, charges, "USD"],
                  [t("Margin", "마진", "الهامش"), charges - activeCost, "USD"],
                ]
              : [
                  [
                    t("Total cost", "조회 원가", "إجمالي التكلفة"),
                    activeCost,
                    "USD",
                  ],
                  first
                    ? [
                        title,
                        new Set(filtered.map((x) => x.Service)).size,
                        "count",
                      ]
                    : [
                        t("Cost change", "전월 대비 증감", "التغير الشهري"),
                        activeCost - (search ? priorSum : d.Summary.Prior),
                        "change",
                      ],
                  [prov, providersInScope, "count"],
                  [badge, filtered.length, "count"],
                ]
          }
        />
      )}
      {(!lone || map) && !source && (
        <div className="pf-row pf-table-heading">
          {map ? (
            <div className="pf-switch">
              {(["services", "customers", "accounts"] as const).map((x, i) => (
                <button
                  key={x}
                  type="button"
                  data-group={x}
                  aria-pressed={group === x}
                  onClick={() => {
                    go(0);
                    location.hash = href(screen, { group: x }, true);
                  }}
                >
                  {
                    [
                      t(
                        "Costs by service",
                        "서비스별 비용",
                        "التكاليف حسب الخدمة",
                      ),
                      t(
                        "Costs by customer",
                        "고객별 비용",
                        "التكاليف حسب العميل",
                      ),
                      t("Allocation details", "배분 상세", "تفاصيل التوزيع"),
                    ][i]
                  }
                </button>
              ))}
            </div>
          ) : (
            <h2>
              {overview
                ? t("Cost by provider", "공급사별 비용", "التكلفة حسب المزوّد")
                : d.SourceAccounts ? t("Cost by allocation","배분 항목별 원가","التكلفة حسب التوزيع") : t(
                    "Cost by account",
                    "계정별 비용",
                    "التكلفة حسب الحساب",
                  )}{" "}
              <small>
                {(overview
                  ? providers.length
                  : onlyExtra
                    ? supplemental.length
                    : filtered.length
                ).toLocaleString()}{" "}
                · USD
              </small>
            </h2>
          )}
          {map && lone && exportButton}
        </div>
      )}
      {d.SourceAccounts && !onlyExtra && !lone && (map || hasParts || !!search || !d.Basis) && (
        <div className="pf-result">
          {(!d.Basis || !!search) && <span>{t("Billing accounts", "청구 계정", "حسابات الفوترة")} <strong>{new Set(filtered.map(r=>d.SourceAccounts?.[r.Account])).size}</strong></span>}
          {map && <>
            <span>{customer} <strong>{customers.toLocaleString()}</strong></span>
            <span>{badge} <strong>{filtered.length.toLocaleString()}</strong></span>
          </>}
          {hasParts && <>
            {map && d.Phase !== "open" && <span>{t("Settled", "정산 확정", "تمت التسوية")} · {t("Monthly default", "월 기본값", "الافتراضي الشهري")} · {d.Policy === "equal" ? t("Equal per customer", "고객별 균등", "بالتساوي بين العملاء") : t("By usage", "사용량 비례", "حسب الاستهلاك")}</span>}
            {!map && <><span>{direct} <strong dir="ltr">{format(directCost)} USD</strong></span>
            <span>{shared} <strong dir="ltr">{format(costs - directCost)} USD</strong></span></>}
          </>}
          {map || source ? (
            <a href={href(map ? "B08" : "S04", {})}>{names[map ? "B08" : "S04"]} ›</a>
          ) : (
            <a href={href("B03", { group: "services", keyword: text })}>
              {t("View cost allocation", "비용 배분 보기", "عرض تكاليف هذه النتائج")} ›
            </a>
          )}
        </div>
      )}
      {!(map && lone) && <div className="pf-row">
        {!source ? (
          <small>
            {map ? (
              d.Phase !== "open" && t("Settled · Read only", "정산 확정 · 조회 전용", "تمت التسوية · للقراءة فقط")
            ) : !overview && (
              <a
                href={href(screen, {
                  provider: "",
                  account: "",
                  business: "",
                  customer: "",
                  keyword: "",
                  area: "",
                })}
              >
                ‹ {t("All providers", "전체 공급사", "كل المزوّدين")}
              </a>
            )}
          </small>
        ) : provider ? (
          <span>
            <a href={href(screen, { provider: "", account: "" })}>
              ‹ {names[screen]}
            </a>{" "}
            · <bdi dir="ltr">{d.Month}</bdi> · {excluded ? t("Billing accounts","청구 계정","حسابات الفوترة") : badge}{" "}
            {excluded ? supplemental.length : filtered.length.toLocaleString()}{" "}
            {item && (
              <>
                {" "}
                · {title} {new Set(filtered.map((x) => x.Service)).size}
              </>
            )}
          </span>
        ) : (
          <span>
            {source
              ? t(
                  "Automatic collection · checked every minute",
                  "자동 수집 · 1분마다 확인",
                  "جمع تلقائي · فحص كل دقيقة",
                )
              : map
                ? t(
                    "Cost before markup",
                    "가산 전 원가",
                    "التكلفة قبل هامش الزيادة",
                  )
                : t(
                    "Service costs by provider",
                    "공급사별 서비스 비용",
                    "تكلفة الخدمات حسب المزوّد",
                  )}
          </span>
        )}
        <div className="pf-tools">
          {source && (
            <small>
              {t("Last check", "마지막 확인", "آخر فحص")}{" "}
              <bdi dir="ltr">
                {d.Checked.slice(0, 19).replace("T", " ")} UTC
              </bdi>
            </small>
          )}
          {map && !lone && !d.SourceAccounts && <a href={href("B08", { area: "" })}>{names.B08} ›</a>}
          {!onlyExtra && exportButton}
        </div>
      </div>}
      {excluded ? (
        <div className="pf-result">
          <strong>
            {excluded} · {notBilled}
          </strong>
          {t(
            "Usage and estimates are not included in cost or invoices.",
            "사용량과 추정액은 원가와 청구서에 포함되지 않습니다.",
            "لا تدخل بيانات الاستخدام والتقديرات في التكلفة أو الفواتير.",
          )}
        </div>
      ) : (
        source && !lone && (
          <Lead
            label={
              item?.Name ??
              t(
                "Total cost in scope",
                "조회 범위 전체 원가",
                "إجمالي تكلفة النطاق",
              )
            }
            value={filtered.length ? format(costs) : "—"}
            hint={
              first || !filtered.length ? (
                d.Month
              ) : (
                <>
                  {d.Month} · {t("Change", "전월 대비", "التغير")}{" "}
                  <bdi dir="ltr">
                    {num(
                      costs -
                        (search ? priorSum : (item?.Prior ?? d.Summary.Prior)),
                      true,
                    )}{" "}
                    USD
                  </bdi>
                </>
              )
            }
          >
            <div>
              {item
                ? t("Share of scope cost", "전체 원가 중 비중", "حصة التكلفة")
                : prov}
              {item ? (
                <Ratio value={costs} total={d.Whole.Cost} />
              ) : (
                <strong>
                  {providersInScope +
                    new Set(supplemental.map((x) => x.Provider)).size}
                </strong>
              )}
            </div>
            <div>
              {d.SourceAccounts ? t("Billable allocations","청구 대상 배분 항목","التوزيعات القابلة للفوترة") : t("Billable accounts", "청구 대상 계정", "الحسابات المفوترة")}
              <strong>{filtered.length.toLocaleString()}</strong>
            </div>
          </Lead>
        )
      )}
      {source && !onlyExtra && (
        <div className="pf-result" role="status">
          {(d.Role==="all" && d.Tenant==="Mirae") && <a href={"#/onboarding?schedule=1&lang="+(params.get("lang")||"en")+(d.SourceAccounts ? "&window="+d.Month+"-01T00:00:00Z"+(/^[a-z]+-0[12]$/.test(accountID) ? "&connection="+accountID.replace("-02","--second").replace("-01","") : "") : "")}>{t("Manage automatic collection","자동 수집 관리","إدارة الجمع التلقائي")}</a>}
          {lone && <a href={href("S04", { provider: lone.Provider, account: lone.Account })}>{names.S04} ›</a>}
          {!lone && <span>{badge} {filtered.length.toLocaleString()} / {d.WholeAccounts.toLocaleString()}</span>}
          {!lone && m && <span>{billingLabel} <bdi dir="ltr">{format(charges)} USD</bdi></span>}
          <span>
            {t("All providers", "전체 공급사", "كل المزوّدين")} · {t("Total cost", "전체 원가", "إجمالي التكلفة")}{" "}
            <bdi dir="ltr">{format(d.Whole.Cost)} USD</bdi>
          </span>
        </div>
      )}
      {single ? (
        <>
        <TraceLink p={p} r={single} />
        <AccountCost key={single.Account} row={single} t={t} month={d.Month} first={first} showProvider={provider !== single.Provider} />
        </>
      ) : (
      <div className="pf-inspect pf-source-list" data-map={map} data-cost-parts={map && !!d.Policy}>
      {!lone && <section className="pf-list">
        {!onlyExtra && (
          <>
            {overview ? (
              <Grid
                t={t}
                title={prov}
                head={[
                  prov,
                  badge,
                  pct,
                  d.Month + " USD",
                  prior,
                  t("Change", "증감", "الفرق"),
                ]}
                rows={providerRows}
              />
            ) : aggregate ? (
              <Grid
                t={t}
                title={group === "services" ? t("Costs by service", "서비스별 비용", "التكاليف حسب الخدمة") : t("Costs by customer", "고객별 비용", "التكاليف حسب العميل")}
                total={totals.size}
                head={[
                  group === "services" ? title : customer,
                  badge,
                  pct,
                  cost + " USD",
                  billingLabel +
                    " USD",
                ]}
                rows={[...totals.entries()]
                  .sort(([, a], [, b]) => b.cost - a.cost)
                  .slice(start, start + size)
                  .map(([id, x]) => ({
                    id,
                    cells: [
                      <Button
                        size="compact"
                        variant="ghost"
                        onClick={() => {
                          location.hash = href(screen, {
                            [group === "services" ? "business" : "customer"]:
                              id,
                            group: "accounts",
                            keyword: text,
                          });
                        }}
                      >
                        {x.label} ›
                      </Button>,
                      numCount(x.count),
                      <Ratio value={x.cost} total={costs} />,
                      num(x.cost),
                      num(x.charge),
                    ],
                  }))}
              />
            ) : (
              <Grid
                t={t}
                title={account}
                total={filtered.length}
                head={[
                  account,
                  title,
                  m ? customer : t("Assigned to", "배분 대상", "الجهة"),
                  ...(map && d.Policy ? [direct, shared] : [pct]),
                  (map ? cost : d.Month) + " USD",
                  ...(map
                    ? [billingLabel + " USD"]
                    : [prior, t("Change", "증감", "الفرق")]),
                ]}
                rows={visible.map((r) => ({
                  id: r.Account,
                  cells: [
                    <DetailButton
                      active={selected === r}
                      select={() => pick(selected === r ? undefined : r.Account)}
                    >
                      <bdi>{r.Account}</bdi>
                    </DetailButton>,
                    <>
                      {r.Service}
                      <small>
                        {d.SourceAccounts ? d.SourceAccounts[r.Account] : r.Name} · {r.Version}
                      </small>
                    </>,
                    <>
                      {r.Customer}
                      <small>
                        {r.Owner} {r.Contract}
                      </small>
                    </>,
                    ...(map && d.Policy ? [
                      num(d.Evidence?.[r.Account]?.Direct ?? null),
                      num(d.Evidence?.[r.Account]?.Shared ?? null),
                    ] : [<bdi dir="ltr" className="pf-num">
                      {costs > 0
                        ? ((r.Cost / costs) * 100).toFixed(2) + "%"
                        : "—"}
                    </bdi>]),
                    num(r.Cost),
                    ...(map
                      ? [num(r.Charge)]
                      : [
                          num(first ? null : r.Prior),
                          num(first ? null : r.Cost - r.Prior, true),
                        ]),
                  ],
                }))}
              />
            )}
            {!overview && pageCount > 1 && (
              <div className="pf-pages">
                <Button
                  size="compact"
                  blocked={!page}
                  onClick={() => { pick(undefined); go(page - 1); }}
                >
                  {t("Previous", "이전", "السابق")}
                </Button>
                <bdi>
                  {page + 1} / {pageCount}
                </bdi>
                <Button
                  size="compact"
                  blocked={page + 1 >= pageCount}
                  onClick={() => { pick(undefined); go(page + 1); }}
                >
                  {t("Next", "다음", "التالي")}
                </Button>
              </div>
            )}
          </>
        )}
        {(supplemental.length > 0 || excluded) && (
          <details open>
            <summary>
              {t(
                "Excluded from billing",
                "청구 제외 · 사용량 및 추정 금액",
                "مستبعد من الفوترة",
              )}{" "}
              · {supplemental.length}
            </summary>
            <Grid
              t={t}
              title={prov}
              head={[
                prov,
                t("Billing account","청구 계정","حساب الفوترة"),
                t("Usage", "사용량", "الاستهلاك"),
                t("Estimate (USD)", "추정액 (USD)", "التقدير بالدولار"),
              ]}
              rows={supplemental.map((x) => ({
                id: x.Account,
                cells: [
                  x.Name + " · " + x.Version,
                  x.Account,
                  x.Usage ? (
                    <bdi className="pf-num">
                      {x.Usage.toLocaleString()} {x.Unit}
                    </bdi>
                  ) : (
                    num(null)
                  ),
                  num(x.Estimate || null),
                ],
              }))}
            />
          </details>
        )}
      </section>}
      {selected && (
        <DetailDrawer
          key={JSON.stringify([d.Version, d.Month, selected.Account, selected.Owner, selected.Contract, selected.Service])}
          title={selected.Customer || selected.Account}
          subtitle={<>
            {lone && !source && <><bdi>{selected.Owner}</bdi> · </>}
            <bdi>{selected.Name}</bdi>
            {selected.Service !== selected.Name && <> · <bdi>{selected.Service}</bdi></>}
            {" · "}<bdi>{d.Month}</bdi>
            {(!lone || !source) && m && selected.Contract && <> · <bdi>{selected.Contract}</bdi></>}
          </>}
          close={lone ? undefined : () => pick(undefined)}
          t={t}
        >
          {lone && source && (
            <dl className="pf-record">
              <div><dt>{account}</dt><dd><bdi>{lone.Account}</bdi></dd></div>
              <div><dt>{customer}</dt><dd><bdi>{lone.Owner}</bdi></dd></div>
              {lone.Contract && <div><dt>{t("Contract", "계약", "العقد")}</dt><dd><bdi>{lone.Contract}</bdi></dd></div>}
              {!first && <>
                <div><dt>{prior} · USD</dt><dd>{num(lone.Prior)}</dd></div>
                <div><dt>{t("Change", "증감", "الفرق")} · USD</dt><dd>{num(lone.Cost - lone.Prior, true)}</dd></div>
              </>}
            </dl>
          )}
          <RecordDetails p={p} r={selected} />
        </DetailDrawer>
      )}
      </div>
      )}
    </>
  );
}
