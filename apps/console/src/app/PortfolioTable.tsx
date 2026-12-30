import { isValidElement, useState, type ReactNode } from "react";
import { DetailButton, DetailDrawer } from "./PortfolioWorkspace";
import { AllocationAmounts, CostEvidence } from "./PortfolioEvidence";
import { Ratio, Summary } from "./PortfolioFacts";
import { Button } from "../shared/controls/Button";
import {
  chargeLabel,
  clearScope,
  portfolioCost,
  directory,
  invoiceForLine,
  inspectionParams,
  updateInspection,
  format,
  type Panel,
  type Translator,
  type Line,
} from "./portfolio-model";
import { portfolioHeaders } from "./portfolio-model";

type GridRow = { id: string; cells: ReactNode[] };
export function Grid({
  title,
  head,
  rows,
  total = rows.length,
  t,
}: {
  title: string;
  head: string[];
  rows: GridRow[];
  total?: number;
  t: Translator;
}) {
  if (!rows.length)
    return (
      <p role="status">
        {t(
          "No matches in this scope.",
          "현재 범위에 일치하는 항목이 없습니다.",
          "لا توجد نتائج ضمن هذا النطاق.",
        )}
      </p>
    );
  if (total === 1 && rows.length === 1) {
    const row = rows[0];
    return (
      <dl className="pf-record" aria-label={title} data-record={row.id}>
        {row.cells.map((cell, i) => (
          <div key={i}>
            <dt>{/^\d{4}-\d{2} USD$/.test(head[i]) ? <bdi dir="ltr">{head[i]}</bdi> : head[i]}</dt>
            <dd>{cell}</dd>
          </div>
        ))}
      </dl>
    );
  }
  return (
    <div className="pf-grid">
      <table aria-label={title}>
        <thead>
          <tr>
            {head.map((h, i) => (
              <th
                key={h}
                scope="col"
                data-amount={String(
                  (
                    rows[0].cells[i] as {
                      props?: { className?: string };
                    }
                  )?.props?.className === "pf-num" ||
                    (isValidElement(rows[0].cells[i]) &&
                      rows[0].cells[i].type === Ratio),
                )}
              >
                {/^\d{4}-\d{2} USD$/.test(h) ? <bdi dir="ltr">{h}</bdi> : h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.id} data-record={r.id}>
              {r.cells.map((c, i) =>
                i === 0 ? (
                  <th key={i} scope="row">
                    {c}
                  </th>
                ) : (
                  <td key={i} data-label={head[i]}>
                    {c}
                  </td>
                ),
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
export function num(value: number | null, delta = false) {
  return (
    <bdi className="pf-num" dir="ltr">
      {value === null ? "—" : (delta && value > 0 ? "+" : "") + format(value)}
    </bdi>
  );
}
function state(s: string, p: Panel) {
  return (
    <span className="pf-state" data-state={s}>
      {p.names[s]}
    </span>
  );
}
export function download(
  header: string[],
  records: (string | number)[][],
  name: string,
) {
  const csv = [header, ...records]
    .map((row) =>
      row.map((s) => '"' + String(s).replace(/"/g, '""') + '"').join(","),
    )
    .join("\r\n");
  const a = document.createElement("a");
  a.href = URL.createObjectURL(
    new Blob(["\ufeff" + csv], { type: "text/csv;charset=utf-8" }),
  );
  a.download = name + ".csv";
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}
function contractRates(d: Panel["data"], r: { ID: string; Contracts: number; Rate: number }) {
  if (!d.ContractRates) return r.Rate + "%";
  return Array.from({ length: r.Contracts }, (_, i) => {
    const id = r.ID + "-" + String(i + 1).padStart(2, "0");
    const rate = d.ContractRates?.[id];
    return <bdi dir="ltr" key={id}>{i > 0 && " · "}{id} {rate == null ? "—" : rate + "%"}</bdi>;
  });
}

export function PortfolioTable(p: Panel) {
  const { data: d, t, names, screen, params, href } = p;
  const home = screen === "U01",
    m = d.Profile === "msp",
    e = d.Profile === "single_enterprise",
    g = d.Profile === "group",
    firstMonth = d.Analysis.History.length === 1;
  const work = ["B08", "I01", "B03"].includes(screen);
  const bills = screen === "I01",
    contracts = screen === "O03",
    compare = screen === "R01",
    allocation = screen === "B03" || screen === "B08";

  const update = (changes: Record<string, string>) => {
    location.hash = href(screen, { page: "", ...changes }, true);
  };
  const unit = m
    ? t("Customer", "고객", "العميل")
    : e
      ? t("Team", "팀", "الفريق")
      : g
        ? t("Affiliate or organization", "계열사·조직", "الشركة أو الوحدة")
        : t("Account", "계정", "الحساب");
  const count = home ? Math.min(d.Rows.length, 5) : d.Rows.length;
  const title = home
    ? m
      ? d.Phase === "issued"
        ? t("Issued invoices", "발행된 청구서", "الفواتير الصادرة")
        : t("Priority customers", "우선 확인할 고객", "عملاء ذوو أولوية")
      : names[directory(d.Profile)]
    : screen === "B08" && m
      ? t("Settlement by customer", "고객별 정산 내역", "التسوية حسب العميل")
      : bills
        ? t("Documents", "문서 목록", "المستندات")
        : contracts
          ? t("Contracts by customer", "고객별 계약", "عقود العملاء")
          : allocation
            ? t("Cost breakdown", "비용 내역", "تفاصيل التكلفة")
            : t("Results", "조회 결과", "النتائج");
  const cost = portfolioCost(t, d),
    status = t("Status", "상태", "الحالة"),
    diff = t("Cost change", "원가 증감", "تغيّر التكلفة");
  const share = t("Internal share", "내부 부담액", "الحصة الداخلية");
  const closing = m && screen === "B08";
  const documents = closing && d.Phase === "issued";
  const customers = m && screen === "O04";
  const scoped = ["customer", "provider", "account", "business"].some((k) =>
    params.get(k),
  );
  const shownCharge = chargeLabel(t, d.Phase, scoped);

  const head = [
    unit,
    ...(compare
      ? [
          t("Previous month", "전월", "الشهر السابق"),
          t("Selected month cost", "선택 월 비용", "تكلفة الشهر المحدد"),
          diff,
        ]
      : bills
        ? [
            t("Document", "문서 번호", "المستند"),
            g || e ? t("Assigned cost", "귀속 원가", "التكلفة المخصصة") : cost,
            ...(m ? [shownCharge] : g || e ? [share] : []),
          ]
        : contracts
          ? [
              t("Contracts", "계약 수", "العقود"),
              t("Markup", "가산율", "نسبة الزيادة"),
              cost,
              shownCharge,
            ]
          : m
            ? [
                closing
                  ? d.Basis ? t("Allocations", "배분 항목", "التوزيعات") : t("Accounts", "계정 수", "الحسابات")
                  : t("Owner", "담당", "المسؤول"),
                ...(documents ? [t("Invoices", "청구서", "الفواتير")] : []),
                cost,
                shownCharge,
                ...(customers
                  ? [
                      t(
                        "Share of matching charges",
                        "조회 청구액 중 비중",
                        "نسبة الرسوم المطابقة",
                      ),
                    ]
                  : []),
                ...(allocation ? [t("Margin", "마진", "الهامش")] : [diff]),
                status,
              ]
            : g || (e && screen==="B08")
              ? [
                  t("Assigned cost", "귀속 원가", "التكلفة المخصصة"),
                  t("Internal share", "내부 부담액", "الحصة الداخلية"),
                  diff,
                  status,
                ]
              : [t("Budget", "예산", "الميزانية"), cost, diff, status]),
  ];
  const rows = (
    home && !m ? [...d.Rows].sort((a, b) => b.Cost - a.Cost) : d.Rows
  )
    .slice(0, count)
    .map((r) => {
      const delta = num(firstMonth ? null : r.Cost - r.Prior, true);
      const id = home
        ? m && d.Phase === "issued"
          ? "I01"
          : directory(d.Profile)
        : screen;
      const target = href(id, { unit: r.ID }, !home);
      return {
        id: r.ID,
        cells: [
          <a href={target}>
            <bdi>{r.Name}</bdi>
            <small>
              {r.Division && e ? names[r.Division] + " · " : ""}
              <bdi>{r.ID}</bdi>
            </small>
          </a>,
          ...(compare
            ? [num(firstMonth ? null : r.Prior), num(r.Cost), delta]
            : bills
              ? [
                  <bdi>
                    {r.Document
                      ? invoiceLabel(r.Document, t)
                      : (e || g) && !r.Services ? t("No allocation", "배분 없음", "لا يوجد توزيع") : t("Provisional", "잠정 명세", "كشف مؤقت")}
                  </bdi>,
                  num(r.Cost),
                  ...(m ? [num(r.Charge)] : g || e ? [num(r.Transfer)] : []),
                ]
              : contracts
                ? [r.Contracts, contractRates(d, r), num(r.Cost), num(r.Charge)]
                : m
                  ? [
                      closing ? (
                        <bdi className="pf-num">{r.Services}</bdi>
                      ) : (
                        r.Manager
                      ),
                      ...(documents
                        ? [
                            r.Document ? (
                              <a href={href("I01", { unit: r.ID, area: "" })}>
                                <bdi>{invoiceLabel(r.Document, t)}</bdi>
                              </a>
                            ) : (
                              "—"
                            ),
                          ]
                        : []),
                      num(r.Cost),
                      num(r.Charge),
                      ...(customers
                        ? [<Ratio value={r.Charge} total={d.Filtered.Charge} />]
                        : []),
                      allocation ? num(r.Margin) : delta,
                      state(r.Status, p),
                    ]
                  : g || (e && screen==="B08")
                    ? [num(r.Cost), num(r.Transfer), delta, state(r.Status, p)]
                    : [num(r.Budget), num(r.Cost), delta, state(r.Status, p)]),
        ],
      };
    });
  if (d.Matches === 1 && rows.length === 1 && m && (contracts || customers)) {
    head.push(t("Margin", "마진", "الهامش"));
    rows[0].cells.push(num(d.Rows[0].Margin));
  }
  if (work && !m && d.Matches === 1 && rows.length === 1) {
    head.push(d.Basis ? t("Allocations", "배분 항목", "التوزيعات") : t("Billing accounts", "청구 계정", "حسابات الفوترة"));
    rows[0].cells.push(d.Rows[0].Services);
    if (bills && !g && !e) {
      head.push(g ? t("Internal share", "내부 부담액", "الحصة الداخلية") : t("Budget", "예산", "الميزانية"));
      rows[0].cells.push(num(g ? d.Filtered.Transfer : d.Filtered.Budget));
    }
  }
  if (home) {
    const indices = m ? [0, 2, 3, 5] : [0, 1, 2, 4];
    const headings = indices.map((i) => head[i]);
    head.splice(0, head.length, ...headings);
    for (const row of rows) row.cells = indices.map((i) => row.cells[i]);
  }
  const last = Math.ceil(d.Matches / d.Size);
  const closed = screen === "U04" && d.Phase === "issued";
  if (closed && !d.Matches)
    return (
      <section className="pf-panel">
        <h2>
          {t("All invoices issued", "청구서 발행 완료", "صدرت كل الفواتير")}
        </h2>
        <a href={href("I01")}>{names.I01}</a>
      </section>
    );
  if (screen === "U04" && !d.States.review && !params.has("state"))
    return (
      <section className="pf-list">
        <h2>
          {t(
            "No cost spikes to check",
            "확인할 비용 급증 건이 없습니다",
            "لا زيادات تستدعي المراجعة",
          )}
        </h2>
        <a href={href("B08")}>{names.B08} ›</a>
      </section>
    );

  return (
    <section className="pf-list">
      <div className="pf-row">
        <h2>
          {title}{" "}
          <small dir="ltr">
            {home
              ? count + " / " + d.Matches.toLocaleString("en-US")
              : d.Matches.toLocaleString("en-US")}{" "}
            · USD
          </small>
        </h2>
        {home && (
          <div className="pf-tools">
            {e && <a href={href("B03")}>{names.B03}</a>}
            <a href={href(directory(d.Profile))}>
              {t("View all", "전체 보기", "عرض الكل")}
            </a>
          </div>
        )}
      </div>
      {screen === "U04" && d.Phase === "issued" && (
        <p>
          {t(
            "Billing is complete for this month.",
            "해당 월은 전체 고객의 청구가 완료됐습니다.",
            "اكتملت فوترة هذا الشهر.",
          )}
        </p>
      )}
      {compare && firstMonth && (
        <p>
          {t(
            "No previous month is available.",
            "비교할 전월 데이터가 없습니다.",
            "لا تتوفر بيانات للشهر السابق.",
          )}
        </p>
      )}
      {screen === "U04" && d.Matches !== 1 && d.Filtered && (
        <div role="status" className="pf-result">
          <span>
            {t("Matches", "조회 결과", "مطابق")} {d.Matches.toLocaleString()} /{" "}
            {d.Total.toLocaleString()}
          </span>
          <strong>
            {t("Matching cost", "조회 원가 합계", "التكلفة المطابقة")}{" "}
            <bdi dir="ltr">{format(d.Filtered.Cost)} USD</bdi>
          </strong>
          {m && (
            <span>
              {shownCharge} <bdi dir="ltr">{format(d.Filtered.Charge)} USD</bdi>
            </span>
          )}
          {!scoped && d.Total !== d.Matches && (
            <small>
              {t(
                "Total cost before filters",
                "필터 적용 전 원가",
                "إجمالي التكلفة قبل التصفية",
              )}{" "}
              <bdi dir="ltr">{format(d.Summary.Cost)} USD</bdi>
            </small>
          )}
        </div>
      )}
      {scoped && (m || d.Profile === "personal") && (bills || documents) && (
        <small>
          {t(
            "Filtered amounts only. Open a document for its full amount.",
            "목록은 선택 범위의 금액입니다. 문서를 열면 전체 금액을 확인할 수 있습니다.",
            "تعرض القائمة المبالغ المطابقة. افتح المستند لعرض المبلغ الكامل.",
          )}
        </small>
      )}
      <Grid title={title} t={t} rows={rows} total={d.Matches} head={head} />
      {!home && last > 1 && (
        <div className="pf-pages">
          {d.Page > 1 && (
            <a href={href(screen, { page: String(d.Page - 1) }, true)}>
              {t("Previous", "이전", "السابق")}
            </a>
          )}
          <label>
            {t("Page", "페이지", "الصفحة")}{" "}
            <select
              data-page-picker=""
              value={d.Page}
              onChange={(ev) => update({ page: ev.target.value })}
            >
              {Array.from({ length: last }, (_, i) => (
                <option key={i}>{i + 1}</option>
              ))}
            </select>{" "}
            / {last}
          </label>
          {d.Page < last && (
            <a href={href(screen, { page: String(d.Page + 1) }, true)}>
              {t("Next", "다음", "التالي")}
            </a>
          )}
        </div>
      )}
    </section>
  );
}

export function ServiceTable({ t, data: d, href }: Panel) {
  const title = t("Provider costs", "공급사별 비용", "تكاليف المزوّدين");
  const firstMonth = d.Analysis.History.length === 1;
  const base = d.Detail?.Cost ?? d.Summary.Cost;
  const rows = (d.Providers ?? []).map((x) => ({
    id: x.ID,
    cells: [
      <a
        href={href("S04", {
          provider: x.ID,
          ...(d.Detail ? { area: d.Detail.ID } : {}),
        })}
      >
        {x.Name} ›
      </a>,
      <Ratio value={x.Cost} total={base} />,
      num(x.Cost),
      num(firstMonth ? null : x.Prior),
      num(firstMonth ? null : x.Cost - x.Prior, true),
    ],
  }));
  return (
    <section className="pf-list">
      <h2>{title} · USD</h2>
      <Grid
        t={t}
        title={title}
        rows={rows}
        head={[
          t("Provider", "공급사", "المزوّد"),
          t("Share of cost", "비용 비중", "حصة التكلفة"),
          d.Month,
          t("Previous month", "전월", "الشهر السابق"),
          t("Change", "증감", "التغير"),
        ]}
      />
    </section>
  );
}

export function PortfolioDetails(p: Panel) {
  const { data: d, t, names, href, screen } = p;
  const r = d.Detail!,
    m = d.Profile === "msp",
    e = d.Profile === "single_enterprise",
    bills = screen === "I01";
  const lines = [...(d.Lines ?? [])].sort((x, y) =>
    m ? y.Charge - x.Charge : y.Cost - x.Cost,
  );
  const provider = (v: Line) =>
    d.Providers?.find((x) => x.ID === v.Provider)?.Name ?? v.Provider;
  const internalShare = d.Profile === "group" && bills;
  const share = t("Internal share", "내부 부담액", "الحصة الداخلية");
  const settlement = m && screen === "B08";
  const [account, setAccount] = useState(() => {
    if (!settlement) return;
    const target = inspectionParams();
    return lines.find(line => line.Account === target.get("inspect") &&
      line.Contract === target.get("contract"))?.Account;
  });
  function select(line?: Line) {
    setAccount(line?.Account);
    if (settlement) updateInspection({ inspect: line?.Account, contract: line?.Contract });
  }
  const lone = lines.length === 1 ? lines[0] : undefined;
  const selected = lone ?? lines.find((line) => line.Account === account);
  const invoice = selected && invoiceForLine(d, selected);
  const allocation = selected && {
    area: "", customer: r.ID, provider: selected.Provider,
    account: d.SourceAccounts?.[selected.Account] ?? selected.Account,
    business: m ? selected.ID : "", inspect: selected.Account,
  };
  const contracts = new Map<string, { cost: number; charge: number }>();
  if (m && screen === "O03") {
    for (const line of lines) {
      if (!line.Contract || line.Owner !== r.ID) continue;
      const group = contracts.get(line.Contract) ?? { cost: 0, charge: 0 };
      group.cost += line.Cost;
      group.charge += line.Charge;
      contracts.set(line.Contract, group);
    }
  }
  const head = [
    e ? t("Service", "서비스", "الخدمة") : t("Provider", "공급사", "المزوّد"),
    d.SourceAccounts ? t("Allocation ID", "배분 ID", "معرّف التوزيع") : t("Account", "계정", "الحساب"),
    ...(m ? [t("Contract", "계약", "العقد")] : []),
  ];
  const rows = lines.map((v, i) => ({
    id: v.ID + "-" + i,
    cells: [
      e ? (
        <>
          {v.Name}
          <small>{provider(v)}</small>
        </>
      ) : settlement ? (
        <><bdi>{v.Name}</bdi><small>{v.ID}</small></>
      ) : (
        v.Name
      ),
      <DetailButton
        active={selected === v}
        select={() => select(selected === v ? undefined : v)}
      >
        <bdi>{v.Account}</bdi>
      </DetailButton>,
      ...(m ? [v.Contract] : []),
      num(v.Cost),
      ...(m ? [num(v.Charge)] : internalShare ? [num(v.Transfer)] : []),
      <Ratio value={m ? v.Charge : v.Cost} total={m ? r.Charge : r.Cost} />,
    ],
  }));
  const reasons: Record<string, string> = {
    mapping: t(
      "Review account ownership before settlement.",
      "정산 전 계정과 서비스의 연결 관계를 확인하세요.",
      "راجع ملكية الحساب قبل التسوية.",
    ),
    contract: t(
      "Review the contract before billing.",
      "청구 전 적용 계약을 확인하세요.",
      "راجع العقد قبل الفوترة.",
    ),
  };
  return (
    <section className="pf-list pf-detail">
      <div className="pf-row">
        <div className="pf-tools">
          <a href={href(screen, { unit: "" }, true)}>
            {t("Back to list", "목록으로", "العودة للقائمة")}
          </a>
          {Object.keys(clearScope).some(key => p.params.get(key)) && (
            <small>{m
              ? t("Full customer total · all contracts", "고객 전체 · 모든 계약", "إجمالي العميل · كل العقود")
              : t("Full details · list filters excluded", "전체 내역 · 목록 필터 제외", "التفاصيل الكاملة دون فلاتر القائمة")}</small>
          )}
        </div>
        <Button
          size="compact"
          onClick={() =>
            download(
              [...head, t("Cost", "비용", "التكلفة"), ...(m ? [t("Charges", "청구액", "الرسوم")] : internalShare ? [share] : [])],
              lines.map((v) => [
                v.Name,
                v.Account,
                ...(m ? [v.Contract] : []),
                format(v.Cost),
                ...(m ? [format(v.Charge)] : internalShare ? [format(v.Transfer)] : []),
              ]),
              r.ID + "-" + d.Month + "-USD",
            )
          }
        >
          {t("Download CSV", "CSV 다운로드", "تنزيل CSV")}
        </Button>
      </div>
      <div className="pf-row pf-customer">
        <h2><bdi>{r.Name}</bdi> <small><bdi>{r.ID}</bdi></small></h2>
        <div className="pf-tools">
          <bdi>{d.Month}</bdi>
          {settlement && d.Split ? <bdi>{(d.Invoices ?? []).length} {t("invoices", "건 발행", "فاتورة")}</bdi> : r.Document ? <bdi>{invoiceLabel(r.Document, t)}</bdi> :
            bills ? t("Provisional", "잠정 명세", "كشف مؤقت") : names[screen]}
          {state(r.Status, p)}
        </div>
      </div>
      <Summary {...p} />
      {!settlement && <div className="pf-tools">
        {m ? <span>{t("Owner", "담당자", "المسؤول")} <bdi>{r.Manager}</bdi></span> : <bdi>{names[r.Division] ?? r.Division}</bdi>}
        {m && !contracts.size && <span>{t("Contract markup", "계약 가산율", "نسبة الزيادة التعاقدية")} {contractRates(d, r)}</span>}
      </div>}
      {m && reasons[r.Status] && <p>{reasons[r.Status]}</p>}
      {contracts.size > 0 && <section className="pf-contracts">
        <h2>{t("Contract totals", "계약별 합계", "المجاميع حسب العقد")} <small>USD</small></h2>
        <Grid
          title={names.O03}
          t={t}
          head={[
            t("Contract", "계약", "العقد"),
            t("Markup", "가산율", "نسبة الزيادة"),
            portfolioCost(t, d),
            chargeLabel(t, d.Phase),
            t("Margin", "마진", "الهامش"),
          ]}
          rows={[...contracts].sort(([a], [b]) => a.localeCompare(b)).map(([id, group]) => {
            const rate = d.ContractRates?.[id] ?? (r.Contracts === 1 ? r.Rate : undefined);
            return {
              id,
              cells: [
                <bdi>{id}</bdi>,
                <bdi dir="ltr" className="pf-num">{rate == null ? "—" : rate + "%"}</bdi>,
                num(group.cost),
                num(group.charge),
                num(group.charge - group.cost),
              ],
            };
          })}
        />
      </section>}
      {bills && (
        <small>
          {t(
            "Sample only. No payment or dispatch.",
            "데모 명세입니다. 실제 결제되거나 발송되지 않습니다.",
            "كشف تجريبي دون دفع أو إرسال.",
          )}
        </small>
      )}
      <div className="pf-row">
        <h2>
          {t("Line items", "세부 내역", "البنود")} <small>USD</small>
        </h2>
        <div className="pf-tools">
          {" "}
          {!bills && (!m || r.Document) && !(settlement && selected) && (
            <a href={href("I01", { unit: r.ID })}>{names.I01}</a>
          )}
          {m && !settlement && screen !== "O03" && (
            <a href={href("O03", { unit: r.ID })}>{names.O03}</a>
          )}
          <a
            href={href("R01", {
              area: r.ID,
              analysis: "trend",
              account: "",
              provider: "",
              business: "",
            })}
          >
            {names.R01}
          </a>
          {e && <a href={href("B03", { area: r.ID })}>{names.B03}</a>}
        </div>
      </div>
      <div className="pf-inspect pf-line-list">
        {!lone && <Grid
          title={r.Name}
          head={[
            ...head,
            portfolioCost(t, d),
            ...(m ? [chargeLabel(t, d.Phase)] : internalShare ? [share] : []),
            m
              ? t("Charge share", "청구액 비중", "حصة الرسوم")
              : t("Cost share", "비용 비중", "حصة التكلفة"),
          ]}
          rows={rows}
          t={t}
        />}
        {selected && allocation && (
          <DetailDrawer
            key={selected.Account}
            title={lone ? selected.Account : r.Name}
            subtitle={<><bdi>{selected.Name}</bdi>{m && <> · <bdi>{selected.ID}</bdi> · <bdi>{selected.Contract}</bdi></>}{e && <> · <bdi>{provider(selected)}</bdi></>} · <bdi>{d.Month}</bdi></>}
            close={lone ? undefined : () => select(undefined)}
            t={t}
          >
            {lone ? <details className="pf-evidence">
              <summary>{t("Calculation","계산 내역","تفاصيل الحساب")}</summary>
              <AllocationAmounts p={p} row={selected} base={invoice?.Base} />
            </details> : <AllocationAmounts p={p} row={selected} base={invoice?.Base} />}
            <CostEvidence p={p} row={selected} />
            <div className="pf-tools">
              {invoice && <a href={href("I01", {
                unit: r.ID, area: "", customer: "", provider: "", account: "", business: "",
                contract: invoice.Contract, inspect: invoice.Account, document: invoice.Number,
              })}>{names.I01} · <bdi>{invoice.Number}</bdi> ›</a>}
              <a href={href("S04", m ? allocation : { area: r.ID, business: "", provider: selected.Provider, account: selected.Account })}>{names.S04} ›</a>
              {m && <a href={href("B03", { ...allocation, group: "accounts" })}>{names.B03} ›</a>}
            </div>
          </DetailDrawer>
        )}
      </div>
      {d.Analysis.History.length > 1 && (
        <details className="pf-more">
          <summary>
            {t(
              "Compare providers with the previous month",
              "공급사별 전월 비교",
              "مقارنة المزوّدين بالشهر السابق",
            )}
          </summary>
          <ServiceTable {...p} />
        </details>
      )}
    </section>
  );
}

export function OrgMapping({
  data: d,
  t,
  names,
  csrf,
  reload,
}: Panel & { csrf: string; reload: () => void }) {
  const [find, search] = useState("");
  const [edit, setEdit] = useState<Line>();
  const [to, setTo] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const can = d.Role === "all" && d.Month === "2026-02";
  const unit = (id: string) => d.Units?.find((x) => x.ID === id);
  const owner = (id: string) => {
    const u = unit(id);
    return u ? names[u.Division] + " / " + u.Name : "—";
  };
  async function save() {
    if (!edit || !to || busy) return;
    setBusy(true);
    try {
      const response = await fetch("/api/v1/demo/portfolio", {
        method: "POST",
        headers: portfolioHeaders(csrf),
        body: JSON.stringify({
          Version: d.Version,
          Revision: d.Revision,
          Team: to,
          Month: d.Month,
          Workload: edit.ID,
        }),
        redirect: "error",
      });
      if (!response.ok || (await response.json()).Revision !== d.Revision + 1)
        throw Error();
      reload();
    } catch {
      setError(true);
      setBusy(false);
    }
  }
  const head = [
    t("Business service", "업무 서비스", "خدمة الأعمال"),
    t("Assigned team", "배분 대상", "الفريق"),
    t("Cost", "비용", "التكلفة"),
    t("Share of scope cost", "조회 범위 내 비용 비중", "الحصة من تكلفة النطاق"),
    ...(can ? [t("Service mapping", "서비스 매핑", "ربط الخدمات")] : []),
  ];
  const visible = (d.Assignments ?? [])
    .filter((x) =>
      [x.ID, x.Name, owner(x.Owner)]
        .join(" ")
        .toLowerCase()
        .includes(find.trim().toLowerCase()),
    )
    .sort((a, b) => b.Cost - a.Cost);
  const rows = visible.map((x) => ({
    id: x.ID,
    cells: [
      <>
        {x.Name}
        <small>{x.ID}</small>
      </>,
      owner(x.Owner),
      num(x.Cost),
      <Ratio value={x.Cost} total={d.Summary.Cost} />,
      ...(can
        ? [
            d.Managed?.[x.ID.split("/")[0]] ? t("Managed by policy","정책 적용 중","تطبق سياسة") : x.Owner ? (
              <Button
                size="compact"
                aria-label={
                  x.Name + " " + x.ID + " " + t("Reassign team", "배분 대상 변경", "تغيير الفريق")
                }
                onClick={() => {
                  setEdit(x);
                  setTo("");
                  setError(false);
                }}
              >
                {t("Reassign team", "배분 대상 변경", "تغيير الفريق")}
              </Button>
            ) : (
              "—"
            ),
          ]
        : []),
    ],
  }));
  return (
    <section className="pf-list">
      <p>
        {can
          ? t(
              "Reassigning a service moves its February cost only. Shared services have separate allocations.",
              "배분 대상을 변경하면 2월 비용만 이동합니다. 공통 서비스는 배분 단위별로 표시됩니다.",
              "يُنقل مبلغ فبراير فقط. تظهر حصص الخدمات المشتركة منفصلة.",
            )
          : d.Month !== "2026-02"
            ? t(
                "This month is closed.",
                "해당 월은 마감되어 변경할 수 없습니다.",
                "أُغلق هذا الشهر.",
              )
            : t(
                "Your access is read-only.",
                "현재 계정은 조회만 가능합니다.",
                "صلاحياتك للقراءة فقط.",
              )}
      </p>
      <div className="pf-row">
        <h2>
          {t("Service assignments", "서비스별 배분 대상", "توزيع الخدمات")}{" "}
          <small>{visible.length.toLocaleString("en-US")} · USD</small>
        </h2>
        <label>
          {t("Service or team", "서비스·팀 검색", "خدمة أو فريق")}
          <input
            type="search"
            data-assignment-search=""
            value={find}
            onChange={(e) => search(e.target.value)}
          />
        </label>
      </div>
      {edit && (
        <dialog
          className="pf-dialog"
          aria-labelledby="pf-title"
          ref={(el) => {
            if (el && !el.open) el.showModal();
          }}
          onCancel={(ev) => {
            if (busy) ev.preventDefault();
            else setEdit(undefined);
          }}
        >
          <form
            onSubmit={(ev) => {
              ev.preventDefault();
              void save();
            }}
          >
            <h2 id="pf-title">
              {edit.Name} · {edit.ID}
            </h2>
            <p>
              {t("Current team", "현재 배분 대상", "الفريق الحالي")} ·{" "}
              {owner(edit.Owner)} · <bdi>{format(edit.Cost)} USD</bdi>
            </p>
            <label>
              {t("New team", "변경할 팀", "الفريق الجديد")}{" "}
              <select
                required
                value={to}
                onChange={(ev) => setTo(ev.target.value)}
              >
                <option value="">
                  {t("Choose a team", "팀 선택", "اختر فريقًا")}
                </option>
                {d.Units?.filter((u) => u.ID !== edit.Owner && !u.ID.startsWith("D")).map((u) => (
                  <option key={u.ID} value={u.ID}>
                    {owner(u.ID)}
                  </option>
                ))}
              </select>
            </label>
            {to && (
              <p>
                {d.Month} · {owner(to)} · <bdi>{format(edit.Cost)} USD</bdi>
              </p>
            )}
            {error && (
              <p role="alert">
                {t(
                  "Could not confirm the change. Refresh and check the assignment.",
                  "저장 결과를 확인하지 못했습니다. 새로 고침 후 배분 대상을 확인하세요.",
                  "تعذّر تأكيد التغيير. حدّث الصفحة وتحقق من الفريق.",
                )}
              </p>
            )}
            <div className="pf-tools">
              <Button blocked={busy} onClick={() => setEdit(undefined)}>
                {t("Cancel", "취소", "إلغاء")}
              </Button>
              {error ? (
                <Button onClick={reload}>
                  {t("Refresh", "새로 고침", "تحديث")}
                </Button>
              ) : (
                <Button
                  type="submit"
                  busy={busy}
                  blocked={!to}
                  variant="primary"
                >
                  {t("Confirm reassignment", "배분 변경 확정", "تأكيد النقل")}
                </Button>
              )}
            </div>
          </form>
        </dialog>
      )}
      <Grid title={names.B03} head={head} rows={rows} t={t} />
    </section>
  );
}

function invoiceLabel(
  numbers: string,
  t: (a: string, b: string, c: string) => string,
) {
  const list = numbers.split(", ");
  return list.length === 1
    ? numbers
    : list.length + t(" invoices", "건", " فواتير");
}
