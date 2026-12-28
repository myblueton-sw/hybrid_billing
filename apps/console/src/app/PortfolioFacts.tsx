import type { ReactNode } from "react";
import { format, type Panel } from "./portfolio-model";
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
export function Summary({ data: d, t, screen, params, names }: Panel) {
  const s = d.Summary;
  const m = d.Profile === "msp",
    g = d.Profile === "group",
    e = d.Profile === "single_enterprise";
  const chargesFirst = screen === "B08" || screen === "O04",
    allocation = screen === "B03";
  const filtered = ["state", "q", "manager"].some((k) => params.get(k));
  const cost = m
    ? t("Supplier cost", "공급 원가", "تكلفة المورد")
    : g
      ? t("External cost", "외부 원가", "التكلفة الخارجية")
      : ["area", "business", "provider", "account"].some((k) =>
            params.get(k),
          ) || d.Role !== "all"
        ? t("Cost in scope", "선택 범위 비용", "التكلفة ضمن النطاق")
        : t("Total service cost", "전체 서비스 비용", "إجمالي تكلفة الخدمات");
  const billed = t("Calculated charges", "계산된 청구액", "الرسوم المحسوبة");
  const budget = t("Budget", "예산", "الميزانية");
  const internal = t(
    "Internal allocation within external cost",
    "외부 원가 중 내부 배분액",
    "التوزيع الداخلي ضمن التكلفة الخارجية",
  );
  const delta = s.Cost - s.Prior;
  if (
    screen === "M01" ||
    screen === "I01" ||
    screen === "U04" ||
    (filtered && screen !== "S04" && !(e && allocation))
  )
    return null;
  const primary =
    m && chargesFirst ? s.Charge : g && allocation ? s.Transfer : s.Cost;
  const label = m && chargesFirst ? billed : g && allocation ? internal : cost;
  const variance = (
    <>
      <bdi>{d.Month}</bdi>
      {d.Analysis.History.length > 1 && (
        <>
          {" "}
          · {t("Cost change", "전월 대비 원가 증감", "التغير في التكلفة")}{" "}
          <bdi dir="ltr">
            {delta > 0 ? "+" : ""}
            {format(delta)} USD
          </bdi>
        </>
      )}
    </>
  );
  const facts: [string, ReactNode][] =
    screen === "S04"
      ? (d.Providers ?? [])
          .slice(0, 2)
          .map((x) => [x.Name, <bdi dir="ltr">{format(x.Cost)} USD</bdi>])
      : m
        ? [
            [
              chargesFirst ? cost : billed,
              <bdi dir="ltr">
                {format(chargesFirst ? s.Cost : s.Charge)} USD
              </bdi>,
            ],
            [
              t("Margin", "마진", "الهامش"),
              <bdi dir="ltr">{format(s.Margin)} USD</bdi>,
            ],
          ]
        : g
          ? [
              [
                allocation ? cost : internal,
                <bdi dir="ltr">
                  {format(allocation ? s.Cost : s.Transfer)} USD
                </bdi>,
              ],
              [budget, <bdi dir="ltr">{format(s.Budget)} USD</bdi>],
            ]
          : [
              [budget, <bdi dir="ltr">{format(s.Budget)} USD</bdi>],
              [
                s.Cost > s.Budget
                  ? t("Over budget by", "예산 초과액", "مقدار التجاوز")
                  : t("Remaining", "남은 예산", "المتبقي"),
                <bdi dir="ltr">{format(Math.abs(s.Budget - s.Cost))} USD</bdi>,
              ],
            ];
  return (
    <Lead
      label={label}
      value={format(primary)}
      hint={
        (m && chargesFirst) || (g && allocation) ? (
          <bdi>{d.Month}</bdi>
        ) : (
          variance
        )
      }
    >
      {screen === "S04" && facts.length > 0 && (
        <small>
          {t("Top providers", "비용 상위 공급사", "أعلى المزوّدين تكلفة")}
        </small>
      )}
      {facts.map(([k, v]) => (
        <div key={k}>
          <span>{k}</span>
          {v}
        </div>
      ))}
    </Lead>
  );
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
                "You can reassign February service costs.",
                "2월 서비스 비용의 배분 대상을 변경할 수 있습니다.",
                "يمكنك تغيير توزيع تكاليف خدمات فبراير.",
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
