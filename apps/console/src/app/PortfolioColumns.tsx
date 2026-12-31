import { useMemo, useState } from "react";
import { format, type Panel, type View } from "./portfolio-model";

type Point = View["Analysis"]["History"][number];
type Props = Pick<Panel, "data" | "params" | "t"> & {
  points: Point[];
  label: string;
};
const limit = 5;

function breakdown({ data, params, t }: Props, axis: string) {
  const { History, Breakdown } = data.Analysis;
  const values = Breakdown?.[axis];
  if (!values) return [];
  const filter = params.get(axis === "service" ? "business" : axis) ||
    (axis === "customer" ? params.get("area") : "");
  const ids = [...new Set(filter?.split("|").map(id => id.trim().toLowerCase()).filter(Boolean))];
  if (ids.length < 2) return [];
  const names = new Map<string, string>();
  const amounts = new Map<string, number[]>();
  for (const [key, costs] of Object.entries(values)) {
    names.set(key.toLowerCase(), key);
    amounts.set(key.toLowerCase(), costs);
  }
  if (axis === "provider" || axis === "customer") {
    for (const x of data.Choices ?? []) {
      if (axis === "provider") names.set(x.Provider.toLowerCase(), x.Name);
      else names.set(x.Owner.toLowerCase(), x.Customer);
    }
  }
  const groups = ids.slice(0, limit).map(id => [id]);
  if (ids.length > limit) groups.push(ids.slice(limit));
  return groups.map((group, i) => {
    const n = group.length;
    const members = group.map(id => names.get(id) ?? id);
    return {
      name: i < limit ? members[0] : t("Other (" + n + ")", "기타 " + n + "개", "أخرى (" + n + ")"),
      members: members.join(", "),
      costs: History.map((_, j) => group.reduce((total, id) => total + (amounts.get(id)?.[j] ?? 0), 0)),
    };
  });
}

function Amount({ cost }: { cost: number }) {
  return <>
    <span dir="ltr" className="pf-exact">{format(cost)}</span>
    <span dir="ltr" className="pf-compact" title={format(cost)}>
      {(cost / 100).toLocaleString("en-US", { notation: "compact", maximumFractionDigits: 1 })}
    </span>
  </>;
}

export function PortfolioColumns(props: Props) {
  const { data, params, points, label, t } = props;
  const { Forecast, History, Breakdown } = data.Analysis;
  const current = History.at(-1)!;
  const ceiling = Math.max(...points.map(x => x.Cost), 1);
  const axes = [
    ["provider", t("Provider", "공급사", "المزوّد")],
    ["customer", t("Customer", "고객", "العميل")],
    ["account", t("Billing account", "청구 계정", "حساب الفوترة")],
    ["service", t("Business service", "업무 서비스", "خدمة الأعمال")],
  ].filter(([key]) => Breakdown?.[key]);
  const [groupBy, setGroupBy] = useState("");
  const [active, setActive] = useState<number | null>(null);
  const axis = axes.find(([key]) => key === groupBy) ?? axes[0];
  const key = axis?.[0] ?? "";
  const parts = useMemo(() => breakdown(props, key), [data, params, t, key]);
  const focus = active === null ? undefined : parts[active];
  return (
    <div className="pf-chart">
      {axes.length > 1 && (
        <label className="pf-axis">
          {t("Group by", "구분 기준", "تجميع حسب")}
          <select value={key} onChange={e => { setGroupBy(e.target.value); setActive(null); }}>
            {axes.map(([id, name]) => <option key={id} value={id}>{name}</option>)}
          </select>
        </label>
      )}
      <div className="pf-columns" role="list" aria-label={label}>
        {points.map(x => {
          const j = History.indexOf(x);
          const estimate = x === Forecast;
          const stacked = !estimate && parts.length > 0 && x.Cost > 0;
          return (
            <div key={x.Month} className="pf-column" data-point={x.Month}
              data-estimate={estimate} data-current={x === current} role="listitem">
              <div className="pf-height">
                <div className="pf-column-fill" style={{ height: (x.Cost / ceiling) * 100 + "%" }}>
                  <Amount cost={x.Cost} />
                  {stacked && <div className="pf-stack">
                    {parts.map((part, i) => {
                      const cost = part.costs[j];
                      const text = part.name + " · " + format(cost) + " USD";
                      return cost > 0 && (
                        <div key={i} data-series={i} data-wide={cost / ceiling > 0.04} data-muted={!!focus && focus !== part}
                          title={text} role="img" aria-label={text}
                          style={{ height: (cost / x.Cost) * 100 + "%" }} />
                      );
                    })}
                  </div>}
                </div>
              </div>
              <bdi dir="ltr">{x.Month}</bdi>
              {estimate && <small>{t("Forecast", "예측", "توقع")}</small>}
              {focus && !estimate && <strong className="pf-focus-value" aria-label={focus.name + " " + format(focus.costs[j]) + " USD"}>
                <Amount cost={focus.costs[j]} />
              </strong>}
            </div>
          );
        })}
      </div>
      {parts.length > 0 && (
        <div className="pf-legend" role="group" aria-label={axis[1]}>
          <div className="pf-legend-head">
            <span>{axis[1]} · <bdi dir="ltr">{current.Month} USD</bdi></span>
            <span>{t("Select to highlight monthly costs", "항목을 누르면 월별 금액이 표시됩니다", "اختر عنصرًا لإبراز تكلفته الشهرية")}</span>
          </div>
          <div className="pf-keys">
            {parts.map((part, i) => {
              const cost = part.costs.at(-1)!;
              return (
                <button type="button" key={i} aria-pressed={part === focus} title={part.members}
                  onClick={() => setActive(part === focus ? null : i)}>
                  <span data-series={i} aria-hidden="true" />
                  <bdi>{part.name}</bdi>
                  <strong dir="ltr">{format(cost)}</strong>
                  {current.Cost > 0 && <small dir="ltr">{(100 * cost / current.Cost).toFixed(1)}%</small>}
                </button>
              );
            })}
          </div>
          {active === limit && focus && <div className="pf-other">{focus.members}</div>}
        </div>
      )}
    </div>
  );
}
