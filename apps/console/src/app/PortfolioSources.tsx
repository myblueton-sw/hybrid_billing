import {inScope} from "./PortfolioMulti";
import { useState } from "react";
import { Button } from "../shared/controls/Button";
import { format, type Account } from "./portfolio-model";
import { Lead, Ratio } from "./PortfolioFacts";
import { Grid, num, download } from "./PortfolioTable";
import { DetailDrawer, Measures } from "./PortfolioWorkspace";
import { Command, type FlowProps } from "./PortfolioFlow";

function Allocate({ p, r }: { p: FlowProps; r: Account }) {
  const { t, data: d } = p;
  const [owner, setOwner] = useState(r.Owner);
  const [contract, setContract] = useState(r.Contract);
  const [service, setService] = useState(r.Service);
  const match = d.Choices?.find((x) => x.Owner === owner);
  const allowed =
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
          {match?.Customer ??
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

function RecordDetails({
  p,
  r,
  drawer = false,
}: {
  p: FlowProps;
  r: Account;
  drawer?: boolean;
}) {
  const { data: d, t, screen, href } = p;
  const body = (
    <>
      {drawer && (
        <>
          <strong className="pf-drawer-amount" dir="ltr">
            {format(r.Cost)} USD
          </strong>
          <span>
            {r.Customer} · {r.Service} {r.Contract}
          </span>
        </>
      )}
      <p>
        {r.Name} · {r.Version} · {d.Month}
      </p>
      <small>
        {t("Receipt", "수집 근거", "مرجع الجمع")}{" "}
        <bdi title={r.Reference}>{r.Reference.slice(0, 12)}…</bdi>
      </small>
      {d.Profile === "msp" &&
        (screen === "B03" ? (
          d.Phase === "open" ? (
            <Allocate p={p} r={r} />
          ) : (
            <small>{t("Closed month", "정산 확정 월", "شهر مقفل")}</small>
          )
        ) : (
          <a href={href("B03", { account: r.Account, area: "" })}>
            {p.names.B03} ›
          </a>
        ))}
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
              f.ConsumedUnit &&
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
    </>
  );
  return drawer ? (
    body
  ) : (
    <details className="pf-record">
      <summary>
        <bdi>{r.Account}</bdi>
      </summary>
      {body}
    </details>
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
  const [page, go] = useState(0);
  const [selected, pick] = useState<Account>();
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
        (inScope(accountID,r.Account)) &&
        (inScope(service,r.Service)) &&
        (!search ||
          [
            r.Account,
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
  const charges = filtered.reduce((s, x) => s + x.Charge, 0);
  const account = t("Billing account", "청구 계정", "حساب الفوترة");
  const prov = t("Provider", "공급사", "المزوّد");
  const title = t("Business service", "업무 서비스", "خدمة الأعمال");
  const customer = t("Customer", "고객", "العميل");
  const cost = t("Cost", "원가", "التكلفة");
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
  const start = page * size;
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
  const customers = new Set(filtered.map((x) => x.Owner)).size;
  const providersInScope = new Set(filtered.map((x) => x.Provider)).size;
  const badge = t("Accounts", "계정 수", "الحسابات");
  return (
    <>
      {!source && !onlyExtra && (
        <Measures
          items={
            map
              ? [
                  [
                    t("Showback cost", "배분 원가", "تكلفة التوزيع"),
                    activeCost,
                    "USD",
                  ],
                  [customer, customers, "count"],
                  [
                    title,
                    new Set(filtered.map((x) => x.Service)).size,
                    "count",
                  ],
                  [badge, filtered.length, "count"],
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
      {!source && (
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
                        "Service Showback",
                        "서비스별 Showback",
                        "عرض حسب الخدمة",
                      ),
                      t(
                        "Customer Showback",
                        "고객별 Showback",
                        "عرض حسب العميل",
                      ),
                      t("Allocate accounts", "계정 배분", "توزيع الحسابات"),
                    ][i]
                  }
                </button>
              ))}
            </div>
          ) : (
            <h2>
              {overview
                ? t("Cost by provider", "공급사별 비용", "التكلفة حسب المزوّد")
                : t(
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
        </div>
      )}
      <div className="pf-row">
        {!source ? (
          <small>
            {map ? (
              aggregate ? (
                t(
                  "Showback uses supplier cost before markup.",
                  "Showback은 계약 가산 전 원가를 기준으로 합니다.",
                  "يعرض التكلفة قبل الزيادة.",
                )
              ) : d.Phase === "open" ? (
                t(
                  "Select an account to change its allocation.",
                  "배분을 변경하려면 계정을 선택하세요.",
                  "اختر حسابًا لتعديل التوزيع.",
                )
              ) : (
                t(
                  "Settled month · Read only",
                  "정산 확정 월 · 조회 전용",
                  "شهر مقفل للقراءة فقط",
                )
              )
            ) : overview ? (
              t(
                "Select a provider to see accounts.",
                "공급사를 선택하면 청구 계정별 비용을 볼 수 있습니다.",
                "اختر المزوّد لعرض الحسابات.",
              )
            ) : (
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
            · <bdi dir="ltr">{d.Month}</bdi> · {account}{" "}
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
                    "Showback · before markup",
                    "Showback · 가산 전 원가",
                    "عرض التكاليف قبل هامش الزيادة",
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
          {map && <a href={href("B08", { area: "" })}>{names.B08} ›</a>}
          {!onlyExtra && (
            <Button
              blocked={!filtered.length}
              data-export=""
              onClick={() =>
                download(
                  [
                    prov,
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
          )}
        </div>
      </div>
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
        source && (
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
              {t("Billable accounts", "청구 대상 계정", "الحسابات المفوترة")}
              <strong>{filtered.length.toLocaleString()}</strong>
            </div>
          </Lead>
        )
      )}
      {selected && (
        <DetailDrawer
          title={selected.Account}
          close={() => pick(undefined)}
          t={t}
        >
          <RecordDetails p={p} r={selected} drawer />
        </DetailDrawer>
      )}
      <section className="pf-list">
        {!onlyExtra && (
          <>
            {source && (
              <div className="pf-result" role="status">
                <span>
                  {t("Accounts", "계정", "الحسابات")}{" "}
                  {filtered.length.toLocaleString()} /{" "}
                  {d.WholeAccounts.toLocaleString()}
                </span>
                <strong>
                  {t(
                    "Matching cost",
                    "조회 원가 합계",
                    "مجموع التكلفة المطابقة",
                  )}{" "}
                  <bdi dir="ltr">{format(costs)} USD</bdi>
                </strong>
                {m && (
                  <span>
                    {charge} <bdi dir="ltr">{format(charges)} USD</bdi>
                  </span>
                )}
              </div>
            )}
            {overview ? (
              <Grid
                t={t}
                title={prov}
                head={[
                  prov,
                  account,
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
                title="Showback"
                head={[
                  group === "services" ? title : customer,
                  account,
                  pct,
                  cost + " USD",
                  t("After markup", "가산·정정 후 청구액", "رسوم بعد التعديل") +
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
                head={[
                  account,
                  title,
                  m ? customer : t("Assigned to", "배분 대상", "الجهة"),
                  pct,
                  d.Month + " USD",
                  ...(map
                    ? [charge + " USD"]
                    : [prior, t("Change", "증감", "الفرق")]),
                ]}
                rows={filtered.slice(start, start + size).map((r) => ({
                  id: r.Account,
                  cells: [
                    source ? (
                      <RecordDetails p={p} r={r} />
                    ) : (
                      <button
                        className="pf-link"
                        aria-haspopup="dialog"
                        type="button"
                        onClick={() => pick(r)}
                      >
                        {r.Account} ›
                      </button>
                    ),
                    <>
                      {r.Service}
                      <small>
                        {r.Name} · {r.Version}
                      </small>
                    </>,
                    <>
                      {r.Customer}
                      <small>
                        {r.Owner} {r.Contract}
                      </small>
                    </>,
                    <bdi dir="ltr" className="pf-num">
                      {costs > 0
                        ? ((r.Cost / costs) * 100).toFixed(2) + "%"
                        : "—"}
                    </bdi>,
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
                  onClick={() => go(page - 1)}
                >
                  {t("Previous", "이전", "السابق")}
                </Button>
                <bdi>
                  {page + 1} / {pageCount}
                </bdi>
                <Button
                  size="compact"
                  blocked={page + 1 >= pageCount}
                  onClick={() => go(page + 1)}
                >
                  {t("Next", "다음", "التالي")}
                </Button>
              </div>
            )}
            {source && filtered.length > 0 && (
              <div className="pf-result">
                <strong>
                  {t(
                    "Matching cost",
                    "조회 원가 합계",
                    "مجموع التكلفة المطابقة",
                  )}{" "}
                  <bdi dir="ltr">{format(costs)} USD</bdi>
                </strong>
                <span>
                  {t("All providers", "전체 공급사", "كل المزوّدين")} ·{" "}
                  {t("Total cost", "전체 원가", "إجمالي التكلفة")}{" "}
                  <bdi dir="ltr">{format(d.Whole.Cost)} USD</bdi>
                </span>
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
                account,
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
      </section>
    </>
  );
}
