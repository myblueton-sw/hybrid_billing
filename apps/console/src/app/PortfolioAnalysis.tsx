import { Lead, Ratio } from "./PortfolioFacts";
import { CostPlot } from "./PortfolioOverview";
import { Button } from "../shared/controls/Button";
import { useState } from "react";
import { format, type Panel, type View } from "./portfolio-model";
import { Grid, num, PortfolioTable, ServiceTable } from "./PortfolioTable";

const count = (v: number) => v.toLocaleString("en-US");
function share(n: number, base: number) {
  return base > 0 ? ((100 * n) / base).toFixed(1) + "%" : "—";
}
function titles(t: Panel["t"]): Record<string, string> {
  return {
    trend: t("Cost trend", "비용 추이", "اتجاه التكلفة"),
    changes: t("Comparison", "전월 비교", "المقارنة"),
    forecast: t("Forecast", "비용 예측", "التوقعات"),
    ai: t("AI costs", "AI 비용", "تكاليف الذكاء الاصطناعي"),
    gpu: t("GPU usage", "GPU 사용량", "استهلاك GPU"),
    tags: t("Tags", "태그 현황", "الوسوم"),
    model: t("Model API", "모델 API", "واجهة النموذج"),
    serverless: t("Serverless AI", "서버리스 AI", "ذكاء اصطناعي بلا خوادم"),
    training: t("GPU training", "GPU 학습", "تدريب GPU"),
    inference: t("GPU inference", "GPU 추론", "استدلال GPU"),
    support: t("Vector DB for RAG", "RAG용 벡터 DB", "قاعدة متجهات للاسترجاع"),
    pending: t(
      "Unconfirmed AI use",
      "AI 용도 미확인",
      "استخدام غير مؤكد للذكاء الاصطناعي",
    ),
    tagged: t("Tagged", "태그 있음", "مع وسوم"),
    empty: t("Untagged", "태그 없음", "بلا وسوم"),
    unknown: t(
      "Tags unavailable",
      "태그 정보 미제공",
      "بيانات الوسوم غير متاحة",
    ),
  };
}
const sections = ["trend", "changes", "forecast", "ai", "gpu", "tags"];
export function CostAnalysis(p: Panel) {
  const { data: d, t, href, params } = p;
  const n = titles(t),
    active = sections.find((x) => x === params.get("analysis")) ?? "trend";
  const link = (key: string) => href("R01", { analysis: key });
  return (
    <>
      <nav className="pf-analysis-nav" aria-label={p.names.R01}>
        {sections.map((key) => (
          <a
            key={key}
            data-analysis={key}
            aria-current={key === active ? "page" : undefined}
            href={link(key)}
          >
            {n[key]}
          </a>
        ))}
      </nav>
      {active === "trend" ? (
        <>
          <CostPlot {...p} view="trend" />
          <ServiceTable {...p} />
        </>
      ) : active === "changes" ? (
        <>
          <Changes {...p} />
          {d.Analysis.History.length > 1 && (
            <details
              className="pf-list"
              open={["q", "state", "sort", "manager", "page"].some((key) =>
                params.has(key),
              )}
            >
              <summary>
                {
                  p.names[
                    d.Profile === "msp"
                      ? "O04"
                      : d.Profile === "single_enterprise"
                        ? "O01"
                        : d.Profile === "group"
                          ? "O04"
                          : "S01"
                  ]
                }
              </summary>
              <PortfolioTable {...p} />
            </details>
          )}
        </>
      ) : active === "forecast" ? (
        <CostPlot {...p} view="forecast" />
      ) : active === "ai" ? (
        <AI {...p} />
      ) : active === "gpu" ? (
        <GPU {...p} key={d.Profile + d.Month + params.get("area")} />
      ) : (
        <Tags {...p} />
      )}
    </>
  );
}

function Changes(p: Panel) {
  const { data: d, t, params } = p;
  const n = titles(t);
  if (d.Analysis.History.length < 2)
    return (
      <p>
        {t(
          "No previous month available.",
          "비교할 전월이 없습니다.",
          "لا تتوفر بيانات للشهر السابق.",
        )}
      </p>
    );
  const items = [...(d.Providers ?? [])].sort(
    (x, y) => Math.abs(y.Cost - y.Prior) - Math.abs(x.Cost - x.Prior),
  );
  const matched = ["manager", "state", "q"].some((key) => params.get(key));
  const { Cost, Prior } = matched ? d.Filtered : d.Summary;
  const change = Cost - Prior;
  return (
    <section className="pf-list">
      {!matched && d.Analysis.Breakdown ? (
        <CostPlot {...p} view="changes" />
      ) : (
        <Lead
          label={t(
            "Change since last month",
            "전월 대비 비용 증감",
            "تغير التكلفة عن الشهر السابق",
          )}
          value={(change > 0 ? "+" : "") + format(change)}
          hint={share(change, Prior)}
        >
          <div>
            {d.Month}
            <bdi dir="ltr">{format(Cost)} USD</bdi>
          </div>
          <div>
            {d.Analysis.History.at(-2)!.Month}
            <bdi dir="ltr">{format(Prior)} USD</bdi>
          </div>
        </Lead>
      )}
      {!matched && (
        <>
          <h2>
            {t(
              "Changes by provider",
              "공급사별 원가 증감",
              "تغيرات التكلفة حسب المزوّد",
            )}{" "}
            · USD
          </h2>
          <Grid
            t={t}
            title={n.changes}
            head={[
              t("Provider", "공급사", "المزوّد"),
              d.Analysis.History.at(-2)!.Month,
              d.Month,
              t("Change", "증감액", "الفرق"),
              "%",
            ]}
            rows={items.map((x) => ({
              id: x.ID,
              cells: [
                x.Name,
                num(x.Prior),
                num(x.Cost),
                num(x.Cost - x.Prior, true),
                <bdi className="pf-num">
                  {share(x.Cost - x.Prior, x.Prior)}
                </bdi>,
              ],
            }))}
          />
        </>
      )}
    </section>
  );
}
function AI({ data: d, t, href }: Panel) {
  const a = d.Analysis,
    n = titles(t);
  const cols = [
    t("Category", "분류", "الفئة"),
    t("Share of AI cost", "AI 비용 비중", "نسبة التكلفة"),
    "USD",
  ];
  const pending = Object.entries(a.Usage).filter(([k]) =>
    k.startsWith("pending/"),
  );
  const rows = Object.entries(a.Usage)
    .filter(([k]) => !k.startsWith("pending/"))
    .sort(([, x], [, y]) => y.BilledCost - x.BilledCost);
  return (
    <section className="pf-list">
      <Lead
        label={n.ai}
        value={format(a.AI)}
        hint={<a href={href("R01", { analysis: "gpu" })}>{n.gpu} ›</a>}
      >
        <div>
          {t(
            "Share of total cost",
            "전체 비용 중 AI 비중",
            "حصة الذكاء الاصطناعي من الإجمالي",
          )}
          <Ratio value={a.AI} total={d.Summary.Cost} />
        </div>
        <div>
          {n.pending} ·{" "}
          {t(
            "Excluded from AI costs only",
            "AI 비용에서만 제외",
            "مستبعد من تكاليف الذكاء الاصطناعي فقط",
          )}
          <bdi dir="ltr">{format(a.Unattributed)} USD</bdi>
        </div>
      </Lead>
      <details>
        <summary>
          {t(
            "How AI costs are classified",
            "AI 비용 분류 기준",
            "طريقة تصنيف تكاليف الذكاء الاصطناعي",
          )}
        </summary>
        <p>
          {t(
            "Based on ServiceCategory and explicit purpose tags. Synthetic SKUs, usage and rates. Model usage is already included.",
            "ServiceCategory와 용도 태그로 분류했습니다. SKU·사용량·요금은 데모 값이며 모델 사용료는 합계에 포함됩니다.",
            "يعتمد التصنيف على فئة الخدمة ووسم الغرض. الأسعار والاستهلاك تجريبية وتكلفة النماذج مشمولة.",
          )}
        </p>
        <small dir="ltr">
          ServiceName · SkuId · ConsumedQuantity · BilledCost
        </small>
      </details>
      <Grid
        t={t}
        title={n.ai}
        head={cols}
        rows={["model", "serverless", "training", "inference", "support"]
          .sort(
            (x, y) =>
              (a.Categories[y]?.Cost ?? 0) - (a.Categories[x]?.Cost ?? 0),
          )
          .map((k) => {
            const v = a.Categories[k];
            return {
              id: k,
              cells: [
                n[k],
                v ? <Ratio value={v.Cost} total={a.AI} /> : num(null),
                num(v?.Cost ?? null),
              ],
            };
          })}
      />
      <details className="pf-more">
        <summary>
          {t(
            "Services and model SKUs",
            "서비스·모델 SKU별 비용",
            "تكاليف الخدمات والنماذج",
          )}
        </summary>
        <Grid
          t={t}
          title="SKU"
          head={[
            cols[0],
            t("Service", "서비스", "الخدمة"),
            "SKU",
            t("Usage", "사용량", "الاستهلاك"),
            "USD",
          ]}
          rows={rows.map(([k, x]) => ({
            id: k,
            cells: [
              n[k.split("/")[0]],
              <>
                {x.ServiceProviderName} · {x.ServiceName}
              </>,
              x.SkuId,
              <bdi className="pf-num">
                {count(x.ConsumedQuantity)} {x.ConsumedUnit}
              </bdi>,
              num(x.BilledCost),
            ],
          }))}
        />
      </details>
      <details className="pf-more">
        <summary>
          {n.pending} ·{" "}
          {t(
            "Excluded from AI costs only",
            "AI 비용에서만 제외",
            "مستبعد من تكاليف الذكاء الاصطناعي فقط",
          )}{" "}
          · {format(a.Unattributed)} USD
        </summary>
        <Grid
          t={t}
          title={n.pending}
          head={[t("Service", "서비스", "الخدمة"), "SKU", "USD"]}
          rows={pending.map(([k, x]) => ({
            id: k,
            cells: [
              x.ServiceProviderName + " · " + x.ServiceName,
              x.SkuId,
              num(x.BilledCost),
            ],
          }))}
        />
      </details>
    </section>
  );
}
function GPU({ data: d, t }: Panel) {
  const [filters, set] = useState<Record<string, string>>({});
  const [page, go] = useState(1);
  const n = titles(t),
    all = d.Analysis.GPU;
  const fields = [
    "ServiceProviderName",
    "ServiceName",
    "Purpose",
    "SkuId",
  ] as const;
  const matches = all.filter(
    (x) =>
      fields.every((k) => !filters[k] || (x[k] || "pending") === filters[k]) &&
      x.ResourceId.toLowerCase().includes(
        (filters.id ?? "").trim().toLowerCase(),
      ),
  );
  const total = matches.reduce((s, x) => s + x.BilledCost, 0);
  const hours = matches.reduce((s, x) => s + x.ConsumedQuantity, 0);
  const update = (key: string, value: string) => {
    set({ ...filters, [key]: value });
    go(1);
  };
  const purpose = t("Purpose", "용도", "الغرض");
  return (
    <section className="pf-list">
      <Lead
        label={t("GPU cost", "GPU 비용", "تكلفة GPU")}
        value={matches.length ? format(total) : "—"}
        unit={matches.length ? "USD" : ""}
      >
        <div>
          {t("Billed hours", "과금 시간", "الساعات المفوترة")}
          <bdi dir="ltr">{matches.length ? count(hours) + " GPU-h" : "—"}</bdi>
        </div>
        <div>
          {t("Matching records", "조회 결과", "السجلات المطابقة")}
          <bdi>{count(matches.length)}</bdi>
        </div>
      </Lead>
      <details>
        <summary>
          {t(
            "How GPU hours are measured",
            "GPU 과금 시간 기준",
            "طريقة احتساب ساعات GPU",
          )}
        </summary>
        <p>
          {t(
            "Billed GPU hours, including unconfirmed use. A node can contain several GPUs. Pools aggregate resources. Utilization is unavailable.",
            "용도 미확인분도 포함한 과금 시간입니다. 노드는 여러 GPU를 포함할 수 있고 pool은 자원 묶음입니다. 실제 가동률은 제공되지 않습니다.",
            "ساعات GPU المفوترة تشمل الاستخدام غير المؤكد. قد تضم العقدة عدة وحدات وتمثل المجموعة موارد مجمعة. نسبة التشغيل غير متاحة.",
          )}
        </p>
        <small dir="ltr">
          ResourceId · ServiceName · SkuId · ConsumedQuantity · BilledCost
        </small>
      </details>
      <div className="pf-tools pf-filters pf-gpu-filters">
        {fields.map((k, i) => (
          <label key={k}>
            {
              [
                t("Provider", "공급사", "المزوّد"),
                t("Service", "서비스", "الخدمة"),
                purpose,
                "SKU",
              ][i]
            }
            <select
              data-gpu={k}
              value={filters[k] ?? ""}
              onChange={(e) => update(k, e.target.value)}
            >
              <option value="">{t("All", "전체", "الكل")}</option>
              {[...new Set(all.map((x) => x[k] || "pending"))]
                .sort()
                .map((v) => (
                  <option key={v} value={v}>
                    {n[v] ?? v}
                  </option>
                ))}
            </select>
          </label>
        ))}
        <label>
          {t("Resource ID", "리소스 ID", "معرّف المورد")}
          <input
            type="search"
            value={filters.id ?? ""}
            onChange={(e) => update("id", e.target.value)}
          />
        </label>
        <Button
          size="compact"
          type="button"
          onClick={() => {
            set({});
            go(1);
          }}
        >
          {t("Reset", "초기화", "إعادة ضبط")}
        </Button>
      </div>
      <Grid
        t={t}
        title={n.gpu}
        head={[
          t("Resource ID", "리소스 ID", "معرّف المورد"),
          t("Service", "서비스", "الخدمة"),
          purpose,
          "SKU",
          "GPU-h",
          "USD / GPU-h",
          "USD",
        ]}
        rows={matches.slice(20 * (page - 1), 20 * page).map((x) => ({
          id: x.ResourceId,
          cells: [
            x.ResourceId,
            <>
              {x.ServiceProviderName}
              <small>{x.ServiceName}</small>
            </>,
            n[x.Purpose || "pending"],
            x.SkuId,
            <bdi className="pf-num">{count(x.ConsumedQuantity)}</bdi>,
            num(x.ConsumedQuantity ? x.BilledCost / x.ConsumedQuantity : null),
            num(x.BilledCost),
          ],
        }))}
      />
      {matches.length > 20 && (
        <label>
          {count(matches.length)} · {t("Page", "페이지", "الصفحة")}
          <select
            data-gpu-page=""
            value={page}
            onChange={(ev) => go(Number(ev.target.value))}
          >
            {Array.from({ length: Math.ceil(matches.length / 20) }, (_, i) => (
              <option key={i}>{i + 1}</option>
            ))}
          </select>
        </label>
      )}
    </section>
  );
}

function Tags({ data: d, t }: Panel) {
  const a = d.Analysis,
    n = titles(t);
  const [chosen, select] = useState("cost-center");
  const keys = Object.keys(a.Tags).sort();
  const key = keys.includes(chosen) ? chosen : keys[0];
  const known =
    (a.TagStatus.tagged?.Cost ?? 0) + (a.TagStatus.empty?.Cost ?? 0);
  const values = Object.entries(a.Tags[key] ?? {}).sort(
    ([, x], [, y]) => y.Cost - x.Cost,
  );
  const missing = known - values.reduce((s, [, v]) => s + v.Cost, 0);
  const records = t("Records", "집계 행", "السجلات");
  const [byKey, setByKey] = useState(false);
  const keyed = byKey && !!key;
  const tagged = a.TagStatus.tagged?.Cost ?? 0;
  const empty = a.TagStatus.empty?.Cost ?? 0;
  const unknown = a.TagStatus.unknown?.Cost ?? 0;
  const providerTitle = t(
    "Untagged costs by provider",
    "공급사별 미태그 비용",
    "التكاليف بلا وسوم حسب المزوّد",
  );
  const keyTitle = t(
    "Costs by tag value",
    "태그 값별 비용",
    "التكاليف حسب قيمة الوسم",
  );
  const entries = keyed
    ? values
    : Object.entries(a.Untagged).sort(([, x], [, y]) => y.Cost - x.Cost);
  const row = ([k, v]: [string, View["Analysis"]["TagStatus"][string]]) => ({
    id: k,
    cells: [
      <bdi>{k}</bdi>,
      <bdi className="pf-num">{count(v.Records)}</bdi>,
      <Ratio value={v.Cost} total={keyed ? known : empty} />,
      num(v.Cost),
    ],
  });
  return (
    <section className="pf-list">
      <Lead
        label={t(
          "Tagged share of total cost",
          "전체 비용 중 태그가 있는 비중",
          "نسبة التكلفة الموسومة من الإجمالي",
        )}
        value={share(tagged, d.Summary.Cost)}
        unit=""
        hint={
          <bdi dir="ltr">
            {format(tagged)} / {format(d.Summary.Cost)} USD
          </bdi>
        }
      >
        <div>
          {n.empty}
          <bdi dir="ltr">{format(empty)} USD</bdi>
        </div>
        <div>
          {n.unknown}
          <bdi dir="ltr">{format(unknown)} USD</bdi>
        </div>
      </Lead>
      <details>
        <summary>
          {t(
            "Tag status and record counts",
            "태그 상태별 집계 내역",
            "حالة الوسوم وعدد السجلات",
          )}
        </summary>
        <p>
          {t(
            "Monthly demo records. Unavailable tag data is excluded from both breakdowns.",
            "월별 데모 집계 행 기준입니다. 태그 정보 미제공분은 아래 두 분석에서 제외합니다.",
            "سجلات تجريبية شهرية. تُستبعد بيانات الوسوم غير المتاحة من كلا التحليلين.",
          )}
        </p>
        <Grid
          t={t}
          title={n.tags}
          head={[n.tags, records, "%", "USD"]}
          rows={["tagged", "empty", "unknown"].map((k) => {
            const x = a.TagStatus[k] ?? { Cost: 0, Records: 0 };
            return {
              id: k,
              cells: [
                n[k],
                <bdi className="pf-num">{count(x.Records)}</bdi>,
                <Ratio value={x.Cost} total={d.Summary.Cost} />,
                num(x.Cost),
              ],
            };
          })}
        />
      </details>
      <div className="pf-row">
        <div className="pf-switch">
          <button
            type="button"
            aria-pressed={!keyed}
            onClick={() => setByKey(false)}
          >
            {providerTitle}
          </button>
          {key && (
            <button
              type="button"
              aria-pressed={keyed}
              data-tag-breakdown=""
              onClick={() => setByKey(true)}
            >
              {keyTitle}
            </button>
          )}
        </div>
        {keyed && (
          <label>
            {t("Tag key", "태그 키", "مفتاح الوسم")}
            <select
              data-tag-key=""
              value={key}
              onChange={(ev) => select(ev.target.value)}
            >
              {keys.map((x) => (
                <option key={x}>{x}</option>
              ))}
            </select>
          </label>
        )}
      </div>
      {keyed && (
        <p>
          {t(
            "Cost missing this key, excluding unavailable tag data",
            "태그 정보 미제공분을 제외한 해당 키 누락 비용",
            "تكلفة السجلات التي تفتقر لهذا المفتاح باستثناء البيانات غير المتاحة",
          )}{" "}
          · <bdi dir="ltr">{format(missing)} USD</bdi>
        </p>
      )}
      <Grid
        t={t}
        title={keyed ? keyTitle : providerTitle}
        head={[
          keyed ? key : t("Provider", "공급사", "المزوّد"),
          records,
          keyed
            ? t(
                "Share of cost with known tag status",
                "태그 상태 확인 비용 중 비중",
                "حصة التكلفة ذات حالة الوسوم المعروفة",
              )
            : t(
                "Share of untagged cost",
                "미태그 비용 중 비중",
                "حصة التكلفة بلا وسوم",
              ),
          "USD",
        ]}
        rows={entries.map(row)}
      />
    </section>
  );
}
