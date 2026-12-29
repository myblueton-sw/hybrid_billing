import { Grid, num } from "./PortfolioTable";
import { format, type Account, type Translator } from "./portfolio-model";

type Fact = Account["Facts"][number];

function usage(f: Fact) {
  return f.ConsumedUnit && Number.isFinite(f.ConsumedQuantity)
    ? <bdi dir="ltr">{f.ConsumedQuantity.toLocaleString("en-US", { maximumFractionDigits: 20 })} {f.ConsumedUnit}</bdi>
    : "—";
}

function Tags({ fact, t }: { fact: Fact; t: Translator }) {
  if (fact.Tags === null)
    return <span>{t("Tags unavailable", "태그 정보 미제공", "الوسوم غير متاحة")}</span>;
  const tags = Object.entries(fact.Tags);
  if (!tags.length) return <span>{t("Untagged", "태그 없음", "بلا وسوم")}</span>;
  return (
    <dl className="pf-attributes">
      {tags.map(([key, value]) => (
        <div key={key}>
          <dt><bdi>{key}</bdi></dt>
          <dd><bdi>{value}</bdi></dd>
        </div>
      ))}
    </dl>
  );
}

export function AccountCost({ row, t, month, first, showProvider }: {
  row: Account;
  t: Translator;
  month: string;
  first: boolean;
  showProvider: boolean;
}) {
  const facts = row.Facts;
  const single = facts.length === 1 ? facts[0] : undefined;
  const amount = (value: number, delta = false) => (
    <bdi dir="ltr">{delta && value > 0 ? "+" : ""}{format(value)}<small>USD</small></bdi>
  );
  const usageLabel = t("Usage", "사용량", "الاستهلاك");
  const showCost = !single || single.BilledCost !== row.Cost;
  const description = t("Service details", "서비스 상세", "تفاصيل الخدمة");
  return (
    <section className="pf-account-cost">
      <header>
        <h2><bdi>{row.Customer || row.Owner}</bdi>{row.Customer && row.Customer !== row.Owner && <small>{row.Owner}</small>}</h2>
        <div className="pf-muted">
          {t("Billing account", "청구 계정", "حساب الفوترة")} <bdi>{row.Account}</bdi>
          {showProvider && <> · <bdi>{row.Name}</bdi></>}
          {row.Service && row.Service !== row.Name && <> · <bdi>{row.Service}</bdi></>}
          {row.Contract && <> · {t("Contract", "계약", "العقد")} <bdi>{row.Contract}</bdi></>}
        </div>
      </header>
      <dl className="pf-measures">
        <div>
          <dt><bdi>{month}</bdi> {t("Cost", "원가", "التكلفة")}</dt>
          <dd>{amount(row.Cost)}</dd>
        </div>
        {!first && <>
          <div>
            <dt>{t("Previous month", "전월 원가", "تكلفة الشهر السابق")}</dt>
            <dd>{amount(row.Prior)}</dd>
          </div>
          <div>
            <dt>{t("Cost change", "전월 대비 증감", "التغير الشهري")}</dt>
            <dd>{amount(row.Cost - row.Prior, true)}</dd>
          </div>
        </>}
        {single && <div><dt>{usageLabel}</dt><dd>{usage(single)}</dd></div>}
      </dl>
      {facts.length > 0 ? (
        <Grid
          t={t}
          title={description}
          head={[
            t("Service", "서비스", "الخدمة"), "SKU",
            t("Resource ID", "리소스 ID", "معرّف المورد"),
            ...(!single ? [usageLabel] : []),
            ...(showCost ? [t("Billed cost", "청구 비용", "تكلفة الفاتورة") + " (USD)"] : []),
          ]}
          rows={facts.map((f, i) => ({
            id: String(i),
            cells: [
              <><bdi>{f.ServiceName || row.Name}</bdi><small>{f.ServiceCategory}</small></>,
              <bdi>{f.SkuId || "—"}</bdi>,
              <bdi>{f.ResourceId || "—"}</bdi>,
              ...(!single ? [<span className="pf-num">{usage(f)}</span>] : []),
              ...(showCost ? [num(f.BilledCost)] : []),
            ],
          }))}
        />
      ) : <p className="pf-muted">{t("No usage details available.", "사용량 상세 정보가 없습니다.", "لا تتوفر تفاصيل الاستخدام.")}</p>}
      <div className="pf-account-evidence">
        {facts.length > 0 && <details>
          <summary>{t("Tags", "태그", "الوسوم")}</summary>
          {facts.map((fact, i) => (
            <div key={i}>
              {!single && <strong><bdi>{fact.ServiceName || row.Name} · {fact.SkuId} · {fact.ResourceId}</bdi></strong>}
              <Tags fact={fact} t={t} />
            </div>
          ))}
        </details>}
        <details>
          <summary>{t("Source details", "수집 근거", "تفاصيل المصدر")} · <bdi>FOCUS {row.Version}</bdi></summary>
          <bdi dir="ltr">{row.Reference || "—"}</bdi>
        </details>
      </div>
    </section>
  );
}
