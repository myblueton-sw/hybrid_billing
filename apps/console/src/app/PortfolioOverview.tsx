import { format, type Panel } from "./portfolio-model";
import { PortfolioTable, Grid, num } from "./PortfolioTable";
import "./portfolio-overview.css";

type Display = "trend" | "changes" | "forecast";
function displayNames(t: Panel["t"]) {
  return {
    trend: t("Trend", "추이", "الاتجاه"),
    changes: t("Compare", "비교", "مقارنة"),
    forecast: t("Forecast", "예측", "توقع"),
  };
}
function changeText(value: number, prior: number) {
  return prior > 0
    ? (value > prior ? "+" : "") +
        (((value - prior) / prior) * 100).toFixed(1) +
        "%"
    : "";
}
export function PortfolioOverview(p: Panel) {
  const { params, href, t, data: d } = p;
  const keys = displayNames(t);
  const view =
    (Object.keys(keys) as Display[]).find((k) => k === params.get("plot")) ??
    "trend";
  return (
    <>
      <div className="pf-dashboard">
        <section className="pf-focus">
          <div className="pf-row">
            <h2>
              {d.Profile === "msp"
                ? t("Supplier cost", "공급 원가", "تكلفة المورد")
                : d.Profile === "group"
                  ? t("External cost", "외부 원가", "التكلفة الخارجية")
                  : params.get("area") || d.Role !== "all"
                    ? t("Cost in scope", "선택 범위 비용", "التكلفة ضمن النطاق")
                    : t(
                        "Total service cost",
                        "전체 서비스 비용",
                        "إجمالي تكلفة الخدمات",
                      )}
            </h2>
            <nav
              className="pf-switch"
              aria-label={t("Cost view", "비용 보기", "عرض التكلفة")}
            >
              {(Object.keys(keys) as Display[]).map((key) => (
                <a
                  key={key}
                  data-view={key}
                  aria-current={key === view ? "page" : undefined}
                  href={href("U01", { plot: key })}
                >
                  {keys[key]}
                </a>
              ))}
            </nav>
          </div>
          <CostPlot {...p} view={view} />
        </section>
        <FocusList {...p} view={view} />
      </div>
      <PortfolioTable {...p} />
    </>
  );
}

export function CostPlot({
  t,
  data: d,
  view,
  screen,
  href,
}: Panel & { view: Display }) {
  const { History: h, Forecast: f, PreviousForecast: previous } = d.Analysis;
  const current = h.at(-1)!,
    prior = h.at(-2),
    forecast = view === "forecast",
    compare = view === "changes";
  const selected = forecast ? f : current;
  const points = forecast ? [...h, f] : compare ? h.slice(-2) : h;
  const base = forecast ? current : prior;
  const ceiling = Math.max(...points.map((x) => x.Cost), 1);
  const growth = base ? changeText(selected.Cost, base.Cost) : "";
  const basis = h.slice(-3);
  const report = screen === "R01";
  const head = t("Month", "기준 월", "الشهر");
  const absent = t(
    "There is no earlier month to compare.",
    "비교할 이전 달이 없습니다.",
    "لا يوجد شهر سابق للمقارنة.",
  );
  return (
    <div className="pf-plot" data-trend={view}>
      <div className="pf-figure">
        <div className="pf-caption">
          <bdi dir="ltr">{selected.Month}</bdi>{" "}
          {forecast
            ? t("Forecast", "예상 비용", "التكلفة المتوقعة")
            : t("Recorded cost", "집계 비용", "التكلفة المسجلة")}
        </div>
        <div className="pf-total">
          <strong dir="ltr">{format(selected.Cost)}</strong> USD
        </div>
        {base ? (
          <div className="pf-caption">
            <bdi dir="ltr">{base.Month}</bdi>{" "}
            {t("comparison", "대비", "مقارنة")}{" "}
            {num(selected.Cost - base.Cost, true)}{" "}
            {growth && <bdi dir="ltr">({growth})</bdi>}
          </div>
        ) : (
          <span className="pf-caption">{absent}</span>
        )}
      </div>
      <div
        className="pf-columns"
        role="list"
        aria-label={displayNames(t)[view]}
      >
        {points.map((x) => {
          const estimate = x === f;
          return (
            <div
              key={x.Month}
              className="pf-column"
              data-point={x.Month}
              data-estimate={estimate}
              data-current={x === current}
              role="listitem"
            >
              <div className="pf-height">
                <div
                  className="pf-column-fill"
                  style={{ height: (x.Cost / ceiling) * 100 + "%" }}
                >
                  <span dir="ltr" className="pf-exact">
                    {format(x.Cost)}
                  </span>
                  <span dir="ltr" className="pf-compact" title={format(x.Cost)}>
                    {(x.Cost / 100).toLocaleString("en-US", {
                      notation: "compact",
                      maximumFractionDigits: 1,
                    })}
                  </span>
                </div>
              </div>
              <bdi dir="ltr">{x.Month}</bdi>
              {estimate && <small>{t("Forecast", "예측", "توقع")}</small>}
            </div>
          );
        })}
      </div>
      {report && forecast && (
        <>
          <p>
            {t("Daily mean", "일평균 산정 기간", "المتوسط اليومي")}{" "}
            <bdi dir="ltr">
              {basis[0].Month} – {current.Month}
            </bdi>{" "}
            × {f.Days}
            {t(" days", "일", " يومًا")}
          </p>
          <details className="pf-method">
            <summary>
              {t("Forecast calculation", "예측 계산 근거", "طريقة حساب التوقع")}
            </summary>
            <p>
              {t(
                "The daily mean excludes seasonality and planned changes. No paid model calls.",
                "계절성이나 신규 서비스 계획을 반영하지 않습니다. 유료 모델 호출 없이 계산합니다.",
                "لا يشمل المتوسط الموسمية أو الخطط الجديدة. لا تُستدعى نماذج مدفوعة.",
              )}
            </p>
            {previous !== null && (
              <p>
                <bdi>{current.Month}</bdi> {t("forecast", "예측", "التوقع")}{" "}
                {num(previous)} ·{" "}
                {t(
                  "Actual minus forecast",
                  "실제 비용과 예측의 차이",
                  "الفعلي ناقص المتوقع",
                )}{" "}
                {num(current.Cost - previous, true)}
              </p>
            )}
            <Grid
              t={t}
              title={displayNames(t).forecast}
              head={[
                head,
                t("Days", "일수", "الأيام"),
                "USD",
                t("Daily mean", "일평균 비용", "المتوسط اليومي"),
              ]}
              rows={basis.map((x) => ({
                id: x.Month,
                cells: [
                  x.Month,
                  x.Days,
                  num(x.Cost),
                  num(Math.round(x.Cost / x.Days)),
                ],
              }))}
            />
          </details>
        </>
      )}
      {!report && (
        <a className="pf-deeper" href={href("R01", { analysis: view })}>
          {forecast
            ? t("Forecast details", "예측 근거 보기", "تفاصيل التوقع")
            : compare
              ? t("All changes", "전체 증감 보기", "كل التغييرات")
              : t("Explore costs", "비용 분석 열기", "تحليل التكلفة")}
        </a>
      )}
    </div>
  );
}

function FocusList({
  data: d,
  t,
  href,
  names,
  view,
}: Panel & { view: Display }) {
  const a = d.Analysis,
    s = d.Summary,
    m = d.Profile === "msp";
  const comparison = view === "changes",
    future = view === "forecast";
  const title = comparison
    ? t(
        "Largest provider changes",
        "공급사별 주요 증감",
        "أكبر تغيرات المزوّدين",
      )
    : future
      ? t("Forecast basis", "예측 산정 기준", "أساس التوقع")
      : m
        ? t("Billing progress", "고객별 처리 현황", "تقدم الفوترة")
        : t("Budget status", "예산 현황", "حالة الميزانية");
  const rows = comparison
    ? [...(d.Providers ?? [])]
        .sort((x, y) => Math.abs(y.Cost - y.Prior) - Math.abs(x.Cost - x.Prior))
        .slice(0, 5)
    : [];
  const basis = a.History.slice(-3);
  const providers = t("Provider costs", "공급사별 비용", "تكاليف المزوّدين");
  return (
    <aside className="pf-context">
      <div className="pf-row">
        <h2>{title}</h2>
        <small>
          {m && !comparison && !future
            ? d.Total.toLocaleString("en-US")
            : comparison || future
              ? "USD"
              : null}
        </small>
      </div>
      {comparison ? (
        a.History.length === 1 ? (
          <p>
            {t(
              "Select a later month.",
              "다음 달부터 비교할 수 있습니다.",
              "اختر شهرًا لاحقًا.",
            )}
          </p>
        ) : (
          <dl>
            {rows.map((x) => (
              <div key={x.ID}>
                <dt>{x.Name}</dt>
                <dd>{num(x.Cost - x.Prior, true)}</dd>
              </div>
            ))}
          </dl>
        )
      ) : future ? (
        <>
          <p>
            {t(
              "Daily mean for the months below ×",
              "아래 기간의 일평균 비용 ×",
              "المتوسط اليومي للفترة أدناه ×",
            )}{" "}
            {a.Forecast.Days}
            {t(" days", "일", " يومًا")}
          </p>
          <dl>
            {basis.map((x) => (
              <div key={x.Month}>
                <dt>
                  <bdi dir="ltr">{x.Month}</bdi>
                </dt>
                <dd>{num(x.Cost)}</dd>
              </div>
            ))}
          </dl>
        </>
      ) : m ? (
        <div className="pf-task-list">
          {["mapping", "contract", "review", "ready", "settled", "issued"]
            .filter((k) => d.States[k])
            .map((k) => (
              <a
                key={k}
                data-status={k}
                href={href(
                  k === "issued"
                    ? "I01"
                    : k === "ready" || k === "settled"
                      ? "B08"
                      : "U04",
                  { state: k },
                )}
              >
                <span>{names[k]}</span>
                <strong>{d.States[k].toLocaleString("en-US")}</strong>
              </a>
            ))}
          <p>
            {t("Calculated charges", "계산된 청구액", "الرسوم المحسوبة")}{" "}
            {num(s.Charge)} USD
          </p>
        </div>
      ) : (
        <>
          <dl>
            <div>
              <dt>{t("Budget", "예산", "الميزانية")}</dt>
              <dd>{num(s.Budget)} USD</dd>
            </div>
            <div>
              <dt>
                {s.Cost > s.Budget
                  ? t("Over budget", "예산 초과액", "تجاوز الميزانية")
                  : t("Remaining", "남은 예산", "المتبقي")}
              </dt>
              <dd>{num(Math.abs(s.Budget - s.Cost))} USD</dd>
            </div>
          </dl>
          <div className="pf-task-list">
            <a href={href("R01", { analysis: "ai" })}>
              {t("AI costs", "AI 비용", "تكاليف الذكاء الاصطناعي")}{" "}
              <span dir="ltr">{num(a.AI)} USD</span>
            </a>
            <a href={href("R01", { analysis: "gpu" })}>
              {t("GPU usage", "GPU 사용량", "استهلاك GPU")}
              <bdi dir="ltr">
                {a.GPU.reduce(
                  (sum, g) => sum + g.ConsumedQuantity,
                  0,
                ).toLocaleString("en-US")}{" "}
                GPU-h
              </bdi>
            </a>
            <a href={href("R01", { analysis: "tags" })}>
              {t("Untagged", "태그 없는 비용", "بلا وسوم")}{" "}
              <span dir="ltr">{num(a.TagStatus.empty?.Cost ?? 0)} USD</span>
            </a>
          </div>
        </>
      )}
      {comparison && a.History.length > 1 && (
        <a href={href("S04")}>{providers}</a>
      )}
    </aside>
  );
}
