import type { ReactNode } from "react";
import { CostSummary } from "./PortfolioCostSummary";
import { chargeLabel, portfolioCost, type Panel } from "./portfolio-model";
export function Lead({
  label,
  value,
  unit = "USD",
  hint,
  children,
}: {
  label: string;
  value: string;
  unit?: string;
  hint?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <div className="pf-lead">
      <div className="pf-figure">
        <span className="pf-caption">{label}</span>
        <div className="pf-total">
          <strong dir="ltr">{value}</strong>
          {unit}
        </div>
        {hint && <div className="pf-caption">{hint}</div>}
      </div>
      {children && <div className="pf-side">{children}</div>}
    </div>
  );
}
export function Ratio({ value, total }: { value: number; total: number }) {
  if (total <= 0 || value < 0) return <bdi className="pf-num">—</bdi>;
  const rate = (value / total) * 100;
  return (
    <span className="pf-num">
      <span className="pf-ratio">
        <span aria-hidden="true">
          <i style={{ width: Math.min(100, rate) + "%" }} />
        </span>
        <bdi dir="ltr">{rate.toFixed(1)}%</bdi>
      </span>
    </span>
  );
}
export function Summary(p: Panel) {
  const { data: d, t, screen, params } = p;
  if (!d.Detail && (screen === "M01" || screen === "U04")) return null;
  const filtered = ["state", "q", "manager"].some((key) => params.get(key));
  const s = d.Detail ?? (filtered ? d.Filtered : d.Summary);
  const msp = d.Profile === "msp";
  const internal = d.Profile === "group" || d.Profile === "single_enterprise";
  const items: [string, number, number?][] = [
    [internal ? t("Assigned cost", "귀속 원가", "التكلفة المخصصة") : portfolioCost(t, d), s.Cost, s.Prior],
  ];
  if (msp) {
    items.push(
      [chargeLabel(t, d.Phase, !d.Detail && filtered), s.Charge],
      [t("Margin", "마진", "الهامش"), s.Charge - s.Cost],
    );
  } else {
    if (internal) items.push([t("Internal share", "내부 부담액", "الحصة الداخلية"), s.Transfer]);
    if (s.Budget > 0) {
      items.push([t("Budget", "예산", "الميزانية"), s.Budget]);
      if (!internal) items.push([
        s.Cost > s.Budget
          ? t("Over budget by", "예산 초과액", "مقدار التجاوز")
          : t("Remaining", "남은 예산", "المتبقي"),
        Math.abs(s.Budget - s.Cost),
      ]);
    }
  }
  return <CostSummary p={p} items={items} />;
}
export function Access({ t, names, data: d, href }: Panel) {
  const units = d.Units ?? [];
  const groups = [...new Set(units.map((x) => x.Division))];
  return (
    <section className="pf-panel pf-permissions">
      <Lead
        label={t("Access level", "조회 범위", "نطاق الوصول")}
        value={names[d.Role]}
        unit=""
        hint={
          d.Role === "all"
            ? t(
                "All teams in this workspace.",
                "이 업무 공간의 모든 팀을 조회할 수 있습니다.",
                "جميع الفرق في مساحة العمل هذه.",
              )
            : t(
                "Only assigned teams are visible. Read only.",
                "허용된 팀의 비용만 조회할 수 있습니다.",
                "للقراءة فقط ضمن الفرق المصرح بها.",
              )
        }
      >
        <div>
          {t("Divisions", "본부", "القطاعات")}
          <strong>{groups.length}</strong>
        </div>
        <div>
          {t("Teams", "팀", "الفرق")}
          <strong>{units.length}</strong>
        </div>
      </Lead>
      {groups.map((g) => (
        <details key={g} open={groups.length === 1}>
          <summary>
            {names[g]} · {units.filter((x) => x.Division === g).length}
          </summary>
          <div className="pf-tools">
            {units
              .filter((x) => x.Division === g)
              .map((x) => (
                <a key={x.ID} href={href("O01", { area: x.ID })}>
                  {x.Name}
                </a>
              ))}
          </div>
        </details>
      ))}
    </section>
  );
}
