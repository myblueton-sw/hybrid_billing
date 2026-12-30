import { Button } from "../shared/controls/Button";
import { type Panel, format } from "./portfolio-model";
import { Grid, download, num } from "./PortfolioTable";

export function UnitDetail({ data: d, t, href, names, screen }: Panel) {
  const r = d.Detail!;
  const lines = d.Lines ?? [];
  const bill = screen === "I01";
  const next = bill ? "B08" : "I01";
  const approved = !!r.Document && d.Internal?.Phase === "approved";
  const cost = t("Assigned cost", "귀속 원가", "التكلفة المخصصة");
  const share = approved
    ? t(
        "Approved internal share",
        "승인된 내부 부담액",
        "الحصة الداخلية المعتمدة",
      )
    : t(
        "Estimated internal share",
        "예상 내부 부담액",
        "الحصة الداخلية المقدّرة",
      );
  const rest = t("Remaining cost", "잔여 원가", "التكلفة المتبقية");
  const title = t(
    "Accounts and policies",
    "계정별 배분 근거",
    "الحسابات والسياسات",
  );
  const head = [
    t("Provider · account", "공급사 · 청구 계정", "المزوّد · الحساب"),
    t("Policy · period", "배분 정책 · 적용 기간", "السياسة · الفترة"),
    cost,
    share,
  ];
  const providers = new Map(d.Providers?.map((x) => [x.ID, x.Name]));
  const entries = lines.map((x) => {
    const policy = d.Applied?.[x.Account];
    const fallback = t("Default", "기본 정책", "القاعدة الافتراضية");
    const name = d.Role === "all" ? policy?.Name || fallback : t("Applied rate", "적용 요율", "النسبة المطبقة");
    const rule = policy?.ID
      ? [name, policy.Group, policy.From + " – " + policy.Through]
          .filter(Boolean)
          .join(" · ")
      : name;
    const rate = policy ? policy.Percent + "%" : "—";
    const provider = providers.get(x.Provider) ?? x.Provider;
    return {
      id: x.Account,
      cells: [
        <>
          <bdi>{provider}</bdi>
          <small>
            <bdi>{x.Account}</bdi>
            {x.Name !== provider && <> · {x.Name}</>}
          </small>
        </>,
        <>
          <bdi>
            {rate} · {name}
          </bdi>
          {policy?.ID && (
            <small>
              <bdi>
                {policy.Group && policy.Group + " · "}
                {policy.From} – {policy.Through}
              </bdi>
            </small>
          )}
        </>,
        num(x.Cost),
        num(x.Transfer),
      ],
      csv: [
        provider + " · " + x.Account,
        rate + " · " + rule,
        format(x.Cost),
        format(x.Transfer),
      ],
    };
  });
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
            download(
              head,
              entries.map((x) => x.csv),
              r.ID + "-" + d.Month + "-USD",
            )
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
            <bdi>{d.Month}</bdi> · {names[r.Division] ?? r.Division} ·{" "}
            <bdi>{[...providers.values()].join(", ")}</bdi>
          </span>
        </div>
        <a href={href(next, { unit: r.ID }, true)}>{names[next]} ›</a>
      </div>
      <div className="pf-unit-calc">
        <dl>
          {[
            [cost, r.Cost],
            [share, r.Transfer],
            [rest, r.Cost - r.Transfer],
          ].map(([label, value]) => (
            <div key={label}>
              <dt>{label}</dt>
              <dd><bdi dir="ltr">{format(Number(value))} USD</bdi></dd>
            </div>
          ))}
        </dl>
        <div>
          <strong>
            {!entries.length ? t("No allocation", "배분 없음", "لا يوجد توزيع") : approved ? (
              <bdi>{r.Document}</bdi>
            ) : d.Internal?.Phase === "pending" ? (
              t("Awaiting independent review", "별도 검토자 승인 대기", "بانتظار مراجع مستقل")
            ) : (
              t("Preview", "승인 전 미리보기", "معاينة قبل الاعتماد")
            )}
          </strong>
          <p>
            {t(
              "The internal share is included in cost. Each account rounds to cents.",
              "내부 부담액은 귀속 원가에 포함됩니다. 계정별로 센트 단위까지 반올림합니다.",
              "الحصة الداخلية جزء من التكلفة. يقرّب كل حساب إلى أقرب سنت.",
            )}
          </p>
          {d.Role !== "all" && (
            <p>{t("Only accessible accounts are included. The full statement may differ.", "조회 권한이 있는 계정만 포함하므로 전체 명세와 다를 수 있습니다.", "تقتصر المبالغ على الحسابات المصرح بها وقد تختلف عن الكشف الكامل.")}</p>
          )}
          {d.Matches > 1 && (
            <p>
              {t("All matching units", "조회 대상 전체", "كل الوحدات المطابقة")}{" "}
              ({d.Matches}) · {cost}{" "}
              <strong dir="ltr">{format(d.Filtered.Cost)} USD</strong>
              {d.Matches <= 5 && d.Rows.length === d.Matches && <><br /><bdi>{d.Rows.map(x => x.Name).join(" · ")}</bdi></>}
            </p>
          )}
        </div>
      </div>
      <div className="pf-row">
        <h3>
          {title} {entries.length > 1 && <small>· USD</small>}
        </h3>
        <a href={href("R01", { area: r.ID, analysis: "trend" })}>
          {names.R01} ›
        </a>
      </div>
      <Grid
        title={title}
        t={t}
        head={entries.length === 1 ? head.slice(0, 2) : head}
        rows={entries.length === 1 ? [{id: entries[0].id, cells: entries[0].cells.slice(0, 2)}] : entries}
      />
    </section>
  );
}
