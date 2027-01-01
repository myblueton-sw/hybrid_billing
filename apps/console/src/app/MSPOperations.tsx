import type { Locale } from "../shared/types";
import {
  address,
  clearScope,
  monthOf,
  paths,
  periods,
  tr,
  type Panel,
} from "./portfolio-model";
import { Grid } from "./PortfolioTable";
import { format } from "./portfolio-model";
import { Measures } from "./PortfolioWorkspace";
import { LedgerReceipts, type ReceiptFilters } from "./RecurringInvoices";

const reconciliation = {
  source: "S04",
  sales: "B08",
  allocation: "B03",
  erp: "I01",
  parallel: "I01",
};
const shared: Record<string, string> = {
  U01: "U01",
  O04: "O04",
  O03: "O03",
  B01: "B03",
  B03: "B03",
  S03: "S03",
  S04: "S04",
  B08: "B08",
  U02: "B08",
  I01: "I01",
  R01: "R01",
};
export function operationsPage(id: string, params: URLSearchParams) {
  if (
    params.get("practice") !== "1" ||
    [
      "exercise",
      "schedule",
      "setup",
      "collected",
      "bill-month",
      "demoFocus",
      "showback",
    ].some((k) => params.has(k))
  )
    return;
  const view = params.get("view") || "erp";
  const screen =
    id === "S06"
      ? Object.hasOwn(reconciliation, view)
        ? reconciliation[view as keyof typeof reconciliation]
        : ""
      : !params.get("view") && shared[id];
  if (!screen) return;
  const scope = new URLSearchParams(params);
  scope.set(
    "cycle-month",
    periods.find(
      (x) =>
        x === params.get("cycle-month") ||
        (!params.get("cycle-month") && x === params.get("returnMonth")),
    ) ?? monthOf(params),
  );
  scope.set("returnMonth", monthOf(scope));
  if (id === "S06") {
    scope.set("view", view);
    for (const key of [
      "unit",
      "state",
      "q",
      "sort",
      "page",
      "manager",
      "group",
      "keyword",
    ])
      scope.delete(key);
  }
  return { id, screen, scope };
}
export function OperationsBar({
  l,
  params,
  id,
  sharedPage,
}: {
  l: Locale;
  params: URLSearchParams;
  id: string;
  sharedPage: boolean;
}) {
  const t = tr(l);
  const month =
    periods.find((x) => x === params.get("cycle-month")) ??
    periods.find((x) => x === params.get("returnMonth")) ??
    monthOf(params);
  const q = new URLSearchParams({
    lang: l,
    portfolio: "msp",
    "cycle-month": month,
    returnMonth: month,
    practice: "1",
  });
  for (const key of Object.keys(clearScope))
    if (params.get(key)) q.set(key, params.get(key)!);
  const target =
    sharedPage || id === "S06" || Object.hasOwn(shared, id) ? id : "U01";
  return (
    <nav className="ops-context">
      <a href={address(l, "msp", q, "U01", { practice: "", returnMonth: "" })}>
        ‹ {t("MSP home", "MSP 홈", "الرئيسية MSP")}
      </a>
      <strong>
        {sharedPage
          ? t("MSP ledger", "MSP 청구 원장", "سجل فوترة MSP")
          : t(
              "Separate exercise data",
              "별도 실습 데이터",
              "بيانات تدريب منفصلة",
            )}
      </strong>
      {sharedPage && <bdi>{month}</bdi>}
      <a
        href={"#" + paths[target] + "?" + q + (sharedPage ? "&exercise=1" : "")}
      >
        {sharedPage
          ? t("Open separate exercise", "별도 실습 열기", "فتح تدريب منفصل")
          : t("MSP ledger", "MSP 청구 원장", "سجل فوترة MSP")}
        {!sharedPage && " · " + month}
      </a>
    </nav>
  );
}
export function ReconcileTabs({ p }: { p: Panel }) {
  const { t, params, href } = p;
  const names = {
    source: t("Source", "원천 대사", "المصدر"),
    sales: t("Sales", "판매 대사", "المبيعات"),
    allocation: t("Allocation", "배분 대사", "التوزيع"),
    erp: t("Odoo entries", "ERP 대사", "قيود Odoo"),
    parallel: t("Cross-check", "교차 대사", "المقارنة"),
  };
  return (
    <nav className="planning-tabs ops-tabs">
      {Object.entries(names).map(([view, name]) => (
        <a
          key={view}
          aria-current={params.get("view") === view ? "page" : undefined}
          href={href("S06", { view })}
        >
          {name}
        </a>
      ))}
    </nav>
  );
}
export function Reconcile({
  filters,
  p,
  l,
  csrf,
}: {
  filters: ReceiptFilters;
  p: Panel & { reload: () => void };
  l: Locale;
  csrf: string;
}) {
  const { t, data: d, params, href, names } = p;
  const view = params.get("view");
  const sales = view === "sales",
    source = view === "source";
  const { Charge, Cost, Margin } = d.Summary;
  const rows = d.InvoiceIndex ?? [];
  const issued = rows.reduce((v, x) => v + x.Total, 0);
  const legacy = d.Phase === "issued" && !d.Split;
  const evidenced = Object.values(d.Evidence ?? {});
  const direct = evidenced.reduce((v, x) => v + x.Direct, 0),
    shared = evidenced.reduce((v, x) => v + x.Shared, 0);
  const diff = t("Difference", "차액", "الفرق");
  const cost = t("Assigned cost", "귀속 원가", "التكلفة المخصصة");
  const billed = t("Issued", "발행 금액", "المفوتر");
  const charge = t("Calculated charges", "계산된 청구액", "الرسوم المحسوبة");
  if (view === "erp" || view === "parallel") {
    if (legacy)
      return (
        <p>
          {t(
            "Consolidated invoices have no account-level entries.",
            "고객 통합 청구서는 계정별 전표가 없습니다.",
            "لا توجد قيود لكل حساب للفواتير المجمعة.",
          )}{" "}
          <a href={href("I01")}>{names.I01}</a>
        </p>
      );
    if (view === "erp")
      return (
        <LedgerReceipts filters={filters} refreshLedger={p.reload} l={l} csrf={csrf} data={d} />
      );
    return (
      <Measures
        items={[
          [charge, Charge, "USD"],
          [billed, issued, "USD"],
          [t("Not issued", "미발행 금액", "غير مفوتر"), Charge - issued, "USD"],
          [t("Documents", "청구서 수", "الفواتير"), rows.length, "count"],
        ]}
      />
    );
  }
  const allocation = new Map<
    string,
    { direct: number; shared: number; accounts: number }
  >();
  for (const item of d.Choices ?? []) {
    const line = d.Evidence?.[item.Account];
    if (!line) continue;
    const part = allocation.get(item.Provider) ?? {
      direct: 0,
      shared: 0,
      accounts: 0,
    };
    part.direct += line.Direct;
    part.shared += line.Shared;
    part.accounts++;
    allocation.set(item.Provider, part);
  }
  const directLabel = t("Direct cost", "직접 원가", "التكلفة المباشرة");
  const sharedLabel = t("Shared cost", "공통 비용", "التكلفة المشتركة");
  const margin = t("Margin", "마진", "الهامش");
  const value = (n: number) => <bdi className="pf-num">{format(n)}</bdi>;
  return (
    <>
      {sales ? (
        <Measures
          items={[
            [cost, Cost, "USD"],
            [t("Margin", "마진", "الهامش"), Margin, "USD"],
            [charge, Charge, "USD"],
            [diff, Charge - Cost - Margin, "USD"],
          ]}
        />
      ) : evidenced.length ? (
        <Measures
          items={[
            [t("Direct cost", "직접 원가", "التكلفة المباشرة"), direct, "USD"],
            [t("Shared cost", "공통 비용", "التكلفة المشتركة"), shared, "USD"],
            [cost, Cost, "USD"],
            [diff, Cost - direct - shared, "USD"],
          ]}
        />
      ) : (
        <p>
          {t(
            "No matching source rows",
            "일치하는 원천 내역이 없습니다.",
            "لا توجد سجلات مطابقة",
          )}
        </p>
      )}
      {(sales || evidenced.length > 0) && (
        <Grid
          t={t}
          title={names.S06 ?? "USD"}
          head={[
            t("Provider", "공급사", "المزوّد"),
            ...(sales
              ? [cost, margin, charge]
              : source
                ? [
                    t("Allocations", "배분 항목", "التخصيصات"),
                    directLabel,
                    sharedLabel,
                  ]
                : [directLabel, sharedLabel, cost]),
            diff + " (USD)",
          ]}
          rows={(d.Providers ?? [])
            .filter((row) => row.Cost || row.Charge)
            .map((row) => {
              const part = allocation.get(row.ID);
              const detail = part
                ? [
                    ...(source
                      ? [
                          <bdi className="pf-num">
                            {part.accounts.toLocaleString()}
                          </bdi>,
                          value(part.direct),
                          value(part.shared),
                        ]
                      : [
                          value(part.direct),
                          value(part.shared),
                          value(row.Cost),
                        ]),
                    value(row.Cost - part.direct - part.shared),
                  ]
                : ["—", "—", "—", "—"];
              return {
                id: row.ID,
                cells: [
                  <a
                    href={href(sales ? "B08" : source ? "S04" : "B03", {
                      view: "",
                      provider: row.ID,
                    })}
                  >
                    {row.Name}
                  </a>,
                  ...(sales
                    ? [
                        value(row.Cost),
                        value(row.Margin),
                        value(row.Charge),
                        value(row.Charge - row.Cost - row.Margin),
                      ]
                    : detail),
                ],
              };
            })}
        />
      )}
      <div className="pf-tools">
        {[source ? "S04" : sales ? "B08" : "B03", "I01"].map((id) => (
          <a key={id} href={href(id, { view: "" })}>
            {names[id]} ›
          </a>
        ))}
      </div>
    </>
  );
}
