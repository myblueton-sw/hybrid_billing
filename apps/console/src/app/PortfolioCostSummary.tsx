import { format, periods, type Panel } from "./portfolio-model";

type Amount = [label: string, current: number, previous?: number];

export function CostSummary({ p, items }: { p: Panel; items: Amount[] }) {
  const { data: d, t } = p;
  const priorMonth = periods[periods.indexOf(d.Month) - 1];
  return (
    <dl className="pc-summary">
      {items.map(([label, value, prior]) => {
        const diff = prior == null ? 0 : value - prior;
        return (
          <div key={label}>
            <dt>{label}</dt>
            <dd>
              <bdi dir="ltr">
                {format(value)} <small>USD</small>
              </bdi>
            </dd>
            {priorMonth && prior != null && (
              <dd className="pc-prior">
                <span>
                  <bdi>{priorMonth}</bdi> <bdi dir="ltr">{format(prior)}</bdi>
                </span>
                <bdi dir="ltr">
                  {diff === 0 ? (
                    t("Unchanged", "변동 없음", "دون تغيير")
                  ) : (
                    <>
                      {diff > 0 ? "+" : ""}
                      {format(diff)}
                      {prior > 0 && Math.abs(diff) * 2000 >= prior && (
                        <>
                          {" "}
                          ({diff > 0 ? "+" : ""}
                          {((100 * diff) / prior).toFixed(1)}%)
                        </>
                      )}
                    </>
                  )}
                </bdi>
              </dd>
            )}
          </div>
        );
      })}
    </dl>
  );
}

export function CostDrivers({ data: d, t }: Panel) {
  const x = d.Trace;
  if (!x?.PreviousMonth) return null;
  const metered =
    !!x.Accounts?.length &&
    x.Accounts.every(
      (a) =>
        !a.Arrived && !a.Departed && d.Applied?.[a.Account]?.Product?.Meter,
    );
  const effects: [string, number][] = [
    [t("Allocation", "배분 변동", "تغير التوزيع"), x.Allocation],
    [
      t("Usage estimate", "사용량 효과(추정)", "أثر الاستهلاك المقدّر"),
      x.Matched ? x.Usage : 0,
    ],
    [
      metered
        ? t("Source cost effect", "원천 원가 변동 효과", "أثر تكلفة المصدر")
        : t(
            "Price, mix and other effects",
            "단가·구성 등 기타 변동",
            "السعر والمزيج وعوامل أخرى",
          ),
      x.Other,
    ],
  ];
  const moves: [string, number][] = [
    [t("Added", "편입", "دخول"), x.Arrivals],
    [t("Removed", "이탈", "خروج"), x.Departures],
    [t("Moved within scope", "범위 내 이동", "نقل داخلي"), x.Moves],
  ];
  const active = effects.filter(([, v]) => v !== 0);
  if (!active.length && !moves.some(([, v]) => v) && !x.RateEffect) return null;
  return (
    <div className="pc-drivers">
      {active.length > 0 && (
        <strong>
          {t("Cost drivers", "원가 변동 요인", "عوامل تغيّر التكلفة")}
        </strong>
      )}
      {active.map(([label, value]) => (
        <span key={label}>
          {label}{" "}
          <bdi dir="ltr">
            {value > 0 ? "+" : ""}
            {format(value)} USD
          </bdi>
        </span>
      ))}
      {moves
        .filter(([, v]) => v > 0)
        .map(([label, value]) => (
          <span key={label}>
            {label} {value}
          </span>
        ))}
      {x.RateEffect !== 0 && (
        <span>
          {t(
            "Rate effect within share change",
            "내부 부담액 증감 중 요율 효과",
            "أثر النسبة ضمن تغير الحصة",
          )}{" "}
          <bdi dir="ltr">
            {x.RateEffect > 0 ? "+" : ""}
            {format(x.RateEffect)} USD
          </bdi>
        </span>
      )}
      <details>
        <summary>{t("Calculation", "계산 기준", "طريقة الحساب")}</summary>
        {!!x.Matched && (
          <p>
            {t(
              "Usage effect ≈ change in matched units × prior unit cost.",
              "사용량 효과 ≈ 동일 항목의 사용량 증감 × 전월 단위 원가",
              "أثر الاستهلاك ≈ فرق الكمية المطابقة × تكلفة الوحدة السابقة",
            )}
          </p>
        )}
        {Object.values(d.Applied ?? {}).some((r) => r.Product?.Meter) && (
          <p>
            {t(
              "Usage share effect ≈ prior source cost × change in usage share.",
              "사용량 비중 효과 ≈ 전월 원천 원가 × 사용량 비중 증감",
              "أثر حصة الاستهلاك ≈ تكلفة المصدر السابقة × تغير الحصة",
            )}
          </p>
        )}
        <p>
          {t(
            "Cost change = allocation + estimated usage effect + remaining cost changes.",
            "원가 증감 = 배분 변동 + 사용량 효과(추정) + 나머지 원가 변동",
            "تغير التكلفة = تغير التوزيع + أثر الاستهلاك المقدّر + بقية التغيرات",
          )}
        </p>
      </details>
    </div>
  );
}
