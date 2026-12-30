import { Fragment, useState } from "react";
import { Button } from "../shared/controls/Button";
import { type Panel, type TraceAccount, format } from "./portfolio-model";
import { download } from "./PortfolioTable";
import { CostChange, Evidence, allocationRatio } from "./PortfolioTrace";

export function UnitDetail(p: Panel) {
  const { data: d, t, href, names, screen } = p;
  const [expanded, setExpanded] = useState(p.params.get("inspect") ?? "");
  const r = d.Detail!;
  const next = screen === "I01" ? "B08" : "I01";
  const accounts = d.Trace?.Accounts ?? [];
  const entries = accounts.filter((x) => !x.Departed);
  const gone = accounts.filter((x) => x.Departed);
  const providers = [...new Set(accounts.map((x) => x.Provider))];
  const unit = new Map(d.Units?.map((x) => [x.ID, x.Name]));
  const name = (id: string) =>
    id
      ? (unit.get(id) ?? id)
      : t("Outside scope", "조회 범위 밖", "خارج النطاق");
  const cost = t("Assigned cost", "귀속 원가", "التكلفة المخصصة");
  const share = t("Internal share", "내부 부담액", "الحصة الداخلية");
  const rest = t("Remaining cost", "잔여 원가", "التكلفة المتبقية");
  const status = !entries.length
    ? t("No allocation", "배분 없음", "لا يوجد توزيع")
    : r.Document
      ? t("Approved", "승인 완료", "معتمد")
      : d.Internal?.Phase === "pending"
        ? t(
            "Awaiting independent review",
            "별도 검토자 승인 대기",
            "بانتظار مراجع مستقل",
          )
        : t(
            "Preview · not approved",
            "미승인",
            "معاينة غير معتمدة",
          );
  const headers = [
    d.Basis ? t("Account · allocation", "청구 계정 · 배분 ID", "الحساب والتوزيع") : t("Provider · account", "공급사 · 계정", "المزوّد والحساب"),
    t("Source → recipient", "원천 → 배분 대상", "المصدر والمستفيد"),
    t("Policy · period", "정책 · 적용 기간", "السياسة والفترة"),
    cost,
    share,
  ];
  const rule = (x: TraceAccount) => {
    const a = d.Applied?.[x.Account];
    const fallback =
      d.Role === "all"
        ? t("Default", "기본 정책", "القاعدة الافتراضية")
        : t("Applied rate", "적용 부담률", "النسبة المطبقة");
    return {
      label: (a?.Product ? t("Recovery rate", "내부 부담률", "نسبة التحميل") + " " : "") + x.Percent + "% · " + (a?.Name || fallback),
      period: a?.From ? a.From + " – " + a.Through : d.Month,
      group: a?.Product ? a.Product.Product+" · "+(a.Product.Meter?(a.Product.Meter.Focus?"FOCUS":t("Recorded usage","등록 사용량","الاستهلاك المسجّل"))+" "+allocationRatio(a.Product)+" "+a.Product.Meter.Metric:t("Weight","배분율","الوزن")+" "+allocationRatio(a.Product))+" · "+a.Product.Owner : a?.Group,
    };
  };
  const amounts = new Map<string, number>();
  function add(id: string, value: number) {
    if (value) amounts.set(id, (amounts.get(id) ?? 0) + value);
  }
  for (const x of entries) {
    add(x.Beneficiary, x.Share);
    add(x.Source, x.Cost - x.Share);
  }
  const csv = entries.map((x) => [
    (d.SourceAccounts?.[x.Account] ?? x.Provider) + " · " + x.Account,
    name(x.Source) + " → " + name(x.Beneficiary),
    [rule(x).label, rule(x).group, d.Applied?.[x.Account]?.Product?.Meter?.Focus?.Selector.Account, rule(x).period].filter(Boolean).join(" · "),
    format(x.Cost),
    format(x.Share),
    format(x.Cost - x.Share),
  ]);
  return (
    <section className="pf-unit-detail">
      <div className="pf-row">
        <a href={href(screen, { unit: "" }, true)}>
          ‹ {t("Back to results", "목록으로", "العودة للنتائج")}
        </a>
        <Button
          size="compact"
          blocked={!entries.length}
          onClick={() =>
            download([...headers, rest], csv, r.ID + "-" + d.Month + "-USD")
          }
        >
          {t("Download CSV", "CSV 다운로드", "تنزيل CSV")}
        </Button>
      </div>
      <div className="pf-row">
        <div>
          <h2>
            <bdi>{r.Name}</bdi> <small>{r.ID}</small>
          </h2>
          <span>
            <bdi>{d.Month}</bdi> · {unit.get(r.Division) ?? names[r.Division] ?? r.Division}
            {providers.length > 0 && (
              <>
                {" "}
                ·{" "}
                <bdi>
                  {providers.length <= 3
                    ? providers.join(", ")
                    : entries.length + " " + (d.Basis ? t("allocations", "배분 항목", "توزيعات") : t("accounts", "계정", "حسابات"))}
                </bdi>
              </>
            )}
          </span>
        </div>
        <div className="pf-tools">
          <a href={href(next, { unit: r.ID }, true)}>{names[next]} ›</a>
          <a href={href("R01", { area: r.ID, analysis: "trend" })}>
            {names.R01} ›
          </a>
        </div>
      </div>
      {d.Matches > 1 && (
        <div className="pf-muted">
          {t("All matching units", "조회 대상 전체", "كل الوحدات المطابقة")} (
          {d.Matches}) · {cost}{" "}
          <bdi dir="ltr">{format(d.Filtered.Cost)} USD</bdi>
          {d.Matches <= 5 && d.Rows.length === d.Matches && (
            <>
              {" "}
              · <bdi>{d.Rows.map((x) => x.Name).join(" · ")}</bdi>
            </>
          )}
        </div>
      )}
      {d.Role !== "all" && (
        <p>
          {t(
            "Only accessible accounts are included. The full statement may differ.",
            "조회 권한이 있는 계정만 포함하므로 전체 명세와 다를 수 있습니다.",
            "تقتصر المبالغ على الحسابات المصرح بها وقد تختلف عن الكشف الكامل.",
          )}
        </p>
      )}
      <dl className="pt-summary">
        {[
          [cost, r.Cost],
          [share, r.Transfer],
          [rest, r.Cost - r.Transfer],
        ].map(([label, value]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>
              <bdi dir="ltr">{format(Number(value))} USD</bdi>
            </dd>
          </div>
        ))}
        <div>
          <dt>{t("Approval status", "승인 상태", "حالة الاعتماد")}</dt>
          <dd>
            {status} · <bdi>{r.Document || d.Month}</bdi>
          </dd>
        </div>
      </dl>
      {entries.length > 0 && (
        <div className="pt-owners">
          <h3>
            {t(
              "Final responsibility",
              "최종 부담 주체",
              "الجهات المتحملة للتكلفة",
            )}
          </h3>
          {Array.from(amounts, ([id, value]) => (
            <span key={id}>
              <bdi>{name(id)}</bdi>{" "}
              <strong dir="ltr">{format(value)} USD</strong>
            </span>
          ))}
          <small>
            {t(
              "The share is part of cost. Remaining cost stays with the source budget.",
              "내부 부담액은 귀속 원가에 포함됩니다. 잔여 원가는 원천 예산에 남습니다.",
              "الحصة جزء من التكلفة ويتحمل المصدر المبلغ المتبقي.",
            )}
          </small>
        </div>
      )}
      <CostChange {...p} />
      {gone.length > 0 && (
        <details className="pt-gone">
          <summary>
            {t(
              "Accounts moved out",
              "배분에서 빠진 계정",
              "حسابات منقولة للخارج",
            )}{" "}
            ({gone.length})
          </summary>
          {gone.map((x) => (
            <p key={x.Account}>
              <bdi>{x.Account}</bdi> ·{" "}
              <bdi>
                {name(x.Previous)} → {name(x.Beneficiary)}
              </bdi>{" "}
              · {t("Prior cost", "전월 원가", "التكلفة السابقة")}{" "}
              <bdi dir="ltr">{format(x.PriorCost)} USD</bdi>
            </p>
          ))}
        </details>
      )}
      {entries.length > 0 && (
        <>
          <div className="pf-row">
            <h3>
              {d.Basis ? t("Allocation breakdown", "항목별 배분 근거", "تفاصيل التوزيع") : t("Account breakdown", "계정별 배분 근거", "تفاصيل الحسابات")} ·
              USD
            </h3>
            <small>
              {t(
                "Open an account to inspect usage and formulas.",
                "계정을 펼쳐 원천 사용량과 산식을 확인하세요.",
                "افتح الحساب لعرض الاستهلاك والحسابات.",
              )}
            </small>
          </div>
          <table className="pt-accounts">
            <thead>
              <tr>
                {headers.map((h) => (
                  <th key={h} scope="col">
                    {h}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {entries.map((x) => {
                const open = expanded === x.Account;
                const a = rule(x);
                return (
                  <Fragment key={x.Account}>
                    <tr>
                      <th scope="row">
                        <button
                          type="button"
                          aria-expanded={open}
                          onClick={() => setExpanded(open ? "" : x.Account)}
                        >
                          <span aria-hidden="true">{open ? "⌄" : "›"}</span>{" "}
                          <bdi>{x.Account}</bdi>
                        </button>
                        <small>
                          <bdi>{d.SourceAccounts?.[x.Account] ?? x.Provider}</bdi>
                          {x.Service !== x.Provider && (
                            <>
                              {" "}
                              · <bdi>{x.Service}</bdi>
                            </>
                          )}
                        </small>
                      </th>
                      <td data-title={headers[1]}>
                        <bdi>{name(x.Source)}</bdi>
                        {x.Source !== x.Beneficiary && (
                          <small>
                            → <bdi>{name(x.Beneficiary)}</bdi>
                          </small>
                        )}
                        {x.Arrived && (
                          <small>
                            {t("Moved in", "당월 편입", "منقول للداخل")}
                          </small>
                        )}
                      </td>
                      <td data-title={headers[2]}>
                        <bdi>{a.label}</bdi>
                        {a.group && (
                          <small>
                            <bdi>{a.group}</bdi>
                          </small>
                        )}
                        <small>
                          <bdi dir="ltr">{a.period}</bdi>
                        </small>
                      </td>
                      <td data-title={headers[3]}>
                        <bdi dir="ltr">{format(x.Cost)}</bdi>
                      </td>
                      <td data-title={headers[4]}>
                        <strong dir="ltr">{format(x.Share)}</strong>
                      </td>
                    </tr>
                    {open && (
                      <tr>
                        <td colSpan={5}>
                          <Evidence p={p} x={x} name={name} />
                        </td>
                      </tr>
                    )}
                  </Fragment>
                );
              })}
            </tbody>
          </table>
        </>
      )}
    </section>
  );
}
