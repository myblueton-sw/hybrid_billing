import { useService } from "../service/context";
import { ProductIntelligence } from "./ProductIntelligence";
import { CostAssistant } from "./CostAssistant";
import type { Evidence } from "./cost-assistant";
import { useEffect, useState } from "react";
import type { Locale } from "../shared/types";
import { text } from "../shared/copy";
import { Button } from "../shared/controls/Button";
import { useLocation } from "../shared/navigation";
import { collectionScope, serviceQuery } from "./service-navigation";
import { providerNames } from "./provider-names";

type Entry = {
  id: string;
  account: string;
  start: string;
  end: string;
  revision: number;
  rows: number;
  last: number;
  totals: [string, string, string, string][];
};
type Group = { key: [string | null]; sum: string };
type Detail = {
  source: Entry;
  key: string;
  groups: Group[] | null;
  evidence?: Evidence;
};
type Props = {
  api: string;
  csrf: string;
  l: Locale;
  initial: string;
  billing: boolean;
  demo: boolean;
  onState: (value: string, items: string[]) => void;
};
export function collectorLink(path: string, l: Locale, id: string) {
  const query = new URLSearchParams(
    typeof location === "undefined" ? "" : location.hash.split("?")[1],
  );
  const next = new URLSearchParams({
    ...collectionScope(query, "/" + path),
    schedule: "1",
    lang: l,
    connection: id,
  });
  const context = serviceQuery(query, "S02");
  for (const key of ["practice", "exercise", "portfolio", "returnMonth", "cycle-month"]) {
    const value = context.get(key);
    if (value) next.set(key, value);
  }
  if (query.get("connection") !== id) {
    for (const key of ["window", "billingMonth", "currency"]) next.delete(key);
  }
  return "#/" + path + "?" + next.toString();
}
export function connectionLabel(x: { id: string; account?: string }) {
  return (
    [x.id.split("--")[1], x.account && "••••" + x.account]
      .filter(Boolean)
      .join(" · ") || "—"
  );
}
function amount(v: string) {
  const [integer, part] = v.split(".");
  return (
    integer.replace(/\B(?=(\d{3})+(?!\d))/g, ",") + (part ? "." + part : "")
  );
}
function accountTitle(entry: Entry) {
  return (
    providerNames[entry.id.split("--")[0]] + " · " + connectionLabel(entry)
  );
}
export function CollectedCosts({
  api,
  csrf,
  l,
  initial,
  billing,
  demo,
  onState,
}: Props) {
  const owner = useService()?.ownerCosts;
  const scenarios = !billing && !owner;
  const t = (en: string, ko: string, ar: string) => text(l, en, ko, ar);
  const [entries, setEntries] = useState<Entry[]>();
  const [error, setError] = useState(false);
  const [refresh, setRefresh] = useState(0);
  const [path, search] = useLocation().split("?");
  const params = new URLSearchParams(search);
  const start = params.get("window");
  const selectedMonth = params.get("billingMonth");
  const month = selectedMonth === "unknown" ? "" : selectedMonth;
  const currency = params.get("currency");
  useEffect(() => {
    const ac = new AbortController();
    setError(false);
    setEntries(undefined);
    void fetch(api + "/costs", {
      cache: "no-store",
      headers: {
        "X-HB-Local-Client": "1",
        "X-HB-Client": "console",
        "X-CSRF-Token": csrf,
      },
      signal: ac.signal,
    })
      .then(async (r) => {
        if (!r.ok) throw Error();
        const data = await r.json();
        if (!ac.signal.aborted) setEntries(data.entries ?? []);
      })
      .catch(() => {
        if (!ac.signal.aborted) setError(true);
      });
    return () => ac.abort();
  }, [api, csrf, refresh]);
  const accounts = [...new Map(entries?.map((x) => [x.id, x])).values()].sort(
    (a, b) => a.id.localeCompare(b.id),
  );
  const id = initial || (accounts.length === 1 ? accounts[0].id : "");
  const [pendingProvider, setPendingProvider] = useState("");
  const provider = id.split("--")[0] || pendingProvider;
  const providers = [...new Set(accounts.map((x) => x.id.split("--")[0]))];
  const perProvider = accounts.filter((x) => x.id.split("--")[0] === provider);
  const windows = entries?.filter((x) => x.id === id) ?? [];
  const record = start ? windows.find((x) => x.start === start) : windows[0];
  const choices = windows.flatMap((x) =>
    x.totals
      .filter((t) => !billing || t[2] === "input")
      .map((t) => ({ window: x.start, total: t })),
  );
  const index = choices.findIndex(
    (x) =>
      x.window === record?.start &&
      (month === null || x.total[0] === month) &&
      (!currency || x.total[1] === currency),
  );
  const total = choices[index]?.total;
  const change = (
    key: string,
    date?: string,
    group?: Entry["totals"][number],
  ) => {
    const q = new URLSearchParams(search);
    q.set("connection", key);
    if (date) q.set("window", date);
    else q.delete("window");
    if (group) {
      q.set("billingMonth", group[0] || "unknown");
      q.set("currency", group[1]);
    } else {
      q.delete("billingMonth");
      q.delete("currency");
    }
    location.hash = path + "?" + q.toString();
  };
  const chooseAccount = (key: string) => {
    const matches = entries?.filter((x) => x.id === key) ?? [];
    const target = matches.find((x) => x.start === record?.start) ?? matches[0];
    const group = target?.totals.find(
      (x) => x[0] === total?.[0] && x[1] === total?.[1],
    );
    change(key, target?.start, group);
  };
  const [detail, setDetail] = useState<Detail>();
  const selection = JSON.stringify([api, id, total]);
  useEffect(() => {
    if (!record || !total) return;
    const ac = new AbortController();
    const [period, unit, kind, expected] = total;
    const report = (groups: Group[] | null, evidence?: Evidence) => {
      if (!ac.signal.aborted)
        setDetail({ source: record, key: selection, groups, evidence });
    };
    const query = {
      view: "supplier",
      connections: [record.id],
      revision: record.revision,
      window: record.start,
      time: {
        basis: "receipt",
        zone: "UTC",
        from: record.start,
        until: record.end,
      },
      measure: "BilledCost",
      filters: { BillingMonth: [period], BillingCurrency: [unit] },
      groupBy: ["ServiceName"],
      bucket: billing ? "month" : "day",
    };
    void fetch(api + "/query", {
      method: "POST",
      cache: "no-store",
      headers: {
        "Content-Type": "application/json",
        "X-HB-Local-Client": "1",
        "X-HB-Client": "console",
        "X-CSRF-Token": csrf,
      },
      signal: ac.signal,
      body: JSON.stringify(query),
    })
      .then(async (response) => {
        if (!response.ok) throw Error();
        const { partitions, snapshot } = await response.json();
        const part = partitions[0];
        if (
          partitions.length !== 1 ||
          part.unit !== unit ||
          part.kind !== (kind === "estimate" ? "estimate" : "supplier") ||
          part.coverage !== "complete" ||
          part.sum !== expected ||
          !Array.isArray(part.groups)
        ) throw Error();
        report(part.groups, { query, snapshot, part });
      })
      .catch(() => report(null));
    return () => ac.abort();
  }, [api, csrf, selection, record, total, billing]);
  const rows = detail && detail.source === record && detail.key === selection
    ? detail.groups
    : undefined;
  const costs = t("Cost explorer", "비용 탐색기", "مستكشف التكاليف");
  const bill = t(
    "Internal billing inputs",
    "월 정산 원가",
    "تكاليف التسوية الداخلية",
  );
  const money = t("Amount", "금액", "المبلغ");
  const unknown = t("No billing month", "청구 월 미확인", "دون شهر فوترة");
  useEffect(() => {
    onState(JSON.stringify([id, record?.revision, index, error]), [
      billing ? "B08:schedule:input" : "S04:schedule:costs",
      ...(scenarios ? ["S04:schedule:scenario-upload"] : []),
      ...(!billing && total && total[2] !== "estimate" ? ["S04:schedule:assistant"] : []),
    ]);
  }, [id, record?.revision, index, error, billing, scenarios, onState, total]);
  return (
    <>
    <section className="fs-schedule">
      <div className="fs-controls fs-cost-head">
        <h2>
          {demo ? t("Demo", "데모", "تجريبي") + " · " : ""}
          {billing ? bill : costs}
        </h2>
        <a href={collectorLink("onboarding", l, id)}>
          {t("Collection", "자동 수집", "الجمع")}
        </a>
        <a
          href={collectorLink(billing ? "source-data" : "billing-runs", l, id)}
        >
          {billing ? costs : bill}
        </a>
        {demo && record && total?.[2] === "input" && (
          <a href={"#/source-data?portfolio=msp&lang=" + l + "&cycle-month=" + total[0] + "&provider=" + provider + "&account=" + provider + (id.endsWith("--second") ? "-02" : "-01")}>
            {t("MSP allocations", "MSP 배분 내역", "توزيعات مزوّد الخدمات")}
          </a>
        )}
        <Button onClick={() => setRefresh((n) => n + 1)}>
          {t("Refresh", "새로 고침", "تحديث")}
        </Button>
      </div>
    </section>
    {scenarios && <ProductIntelligence api={api} csrf={csrf} l={l} />}
    <section className="fs-schedule">
      {scenarios && <details className="fs-group-upload">
        <summary>{t("AWS EC2 · RI and Savings Plans calculator","AWS EC2 · RI 및 Savings Plans 계산기","AWS EC2 · حاسبة RI وSavings Plans")}</summary>
        <CostAssistant api={api} csrf={csrf} demo={demo} l={l}/>
      </details>}
      {error ? (
        <p role="alert">
          {t(
            "Could not load costs. Refresh to retry.",
            "비용을 불러오지 못했습니다. 새로 고침으로 다시 시도하세요.",
            "تعذّر تحميل التكاليف. حدّث لإعادة المحاولة.",
          )}
        </p>
      ) : !entries ? (
        <p role="status">{t("Loading…", "불러오는 중…", "جارٍ التحميل…")}</p>
      ) : (
        <>
          {accounts.length > 0 && (
            <div className="fs-bar fs-cost-filters">
              <label>
                {t("Provider", "공급사", "المزوّد")}
                <select
                  data-field="provider"
                  value={provider}
                  onChange={(e) => {
                    const next = accounts.filter(x => x.id.split("--")[0] === e.target.value);
                    setPendingProvider(e.target.value);
                    if (next.length === 1) chooseAccount(next[0].id);
                    else change("");
                  }}
                >
                  {!providers.includes(provider) && (
                    <option disabled value={provider}>
                      —
                    </option>
                  )}
                  {providers.map((k) => (
                    <option value={k} key={k}>
                      {providerNames[k]}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                {t("Billing account", "청구 계정", "حساب الفوترة")}
                <select
                  data-field="account"
                  disabled={
                    !perProvider.length || (perProvider.length === 1 && perProvider[0].id === id)
                  }
                  value={id}
                  onChange={(e) => chooseAccount(e.target.value)}
                >
                  {!perProvider.some((x) => x.id === id) && (
                    <option disabled value={id}>
                      —
                    </option>
                  )}
                  {perProvider.map((x) => (
                    <option key={x.id} value={x.id}>
                      {connectionLabel(x)}
                    </option>
                  ))}
                </select>
              </label>
              {windows.length > 0 && (
                <label>
                  {t(
                    "Collection window · UTC, end excluded",
                    "수집 기간 · UTC, 종료일 제외",
                    "فترة الجمع · UTC، دون تاريخ النهاية",
                  )}
                  <select
                    data-field="window"
                    value={record?.start ?? ""}
                    disabled={windows.length === 1 && !!record}
                    onChange={(e) => change(id, e.target.value)}
                  >
                    {!record && (
                      <option disabled value="">
                        —
                      </option>
                    )}
                    {windows.map((x) => (
                      <option key={x.start} value={x.start}>
                        {x.start.slice(0, 10)} – {x.end.slice(0, 10)}
                      </option>
                    ))}
                  </select>
                </label>
              )}
              {choices.length > 0 && (
                <label>
                  {t(
                    "Billing month and currency",
                    "청구 월 및 통화",
                    "شهر الفوترة والعملة",
                  )}
                  <select
                    data-field="billing"
                    value={index}
                    disabled={choices.length === 1 && index === 0}
                    onChange={(e) => {
                      const choice = choices[Number(e.target.value)];
                      change(id, choice.window, choice.total);
                    }}
                  >
                    {index < 0 && (
                      <option value="-1" disabled>
                        —
                      </option>
                    )}
                    {choices.map(({ window, total: [m, c] }, i) => (
                      <option key={i} value={i}>
                        {m || unknown} · {c}
                        {choices.some(
                          (x) =>
                            x.window !== window &&
                            x.total[0] === m &&
                            x.total[1] === c,
                        )
                          ? " · " + window.slice(0, 10)
                          : ""}
                      </option>
                    ))}
                  </select>
                </label>
              )}
            </div>
          )}
          {!id && accounts.length > 1 ? (
            <p role="status">{t("Choose a service and billing account.","서비스와 청구 계정을 선택하세요.","اختر الخدمة وحساب الفوترة.")}</p>
          ) : (!!start && !record) || (choices.length > 0 && !total) ? (
            <p role="status">
              {t(
                "No costs from verified deliveries match these filters.",
                "검증된 수집본에서 선택한 조건에 맞는 비용을 찾을 수 없습니다.",
                "لا توجد تكاليف مطابقة لهذه الفلاتر في الدفعات التي تم التحقق منها.",
              )}
            </p>
          ) : !record ? (
            <p role="status">
              {t(
                "Check the first delivery in Collection.",
                "자동 수집에서 첫 수집 결과를 확인하세요.",
                "تحقق من الدفعة الأولى في الجمع.",
              )}
            </p>
          ) : (
            <>
              <p>
                <strong aria-live="polite">
                  <bdi>{accountTitle(record)}</bdi>
                </strong>
                {" · "}
                {t(
                  "Delivery verified",
                  "원본 검증 시각",
                  "وقت التحقق من الدفعة",
                )}{" "}
                ·{" "}
                <bdi>
                  {new Date(record.last * 1000)
                    .toISOString()
                    .slice(0, 19)
                    .replace("T", " ")}{" "}
                  UTC
                </bdi>{" "}
                · {record.rows.toLocaleString(l)}{" "}
                {t("source rows", "원본 행", "صفوف المصدر")}
              </p>
              {id.split("--")[0] === "coreweave" ? (
                <p role="status">
                  {t(
                    "Usage only. This report contains no billed cost.",
                    "사용량 전용 보고서입니다. 청구 원가가 제공되지 않습니다.",
                    "تقرير استخدام فقط. لا يتضمن تكلفة مفوترة.",
                  )}
                </p>
              ) : !total ? (
                <p role="status">
                  {t(
                    "Usage only, estimates and charges without a calendar billing month cannot be settled.",
                    "사용량 전용 데이터, 추정액, 청구 월이 확인되지 않은 비용은 월 정산에서 제외됩니다.",
                    "تُستبعد بيانات الاستخدام فقط والتقديرات والتكاليف التي لا تحمل شهر فوترة من التسوية.",
                  )}
                </p>
              ) : rows === undefined ? (
                <p role="status">{t("Loading…", "불러오는 중…", "جارٍ التحميل…")}</p>
              ) : rows === null ? (
                <p role="alert">{t(
                  "Could not load costs. Refresh to retry.",
                  "비용을 불러오지 못했습니다. 새로 고침으로 다시 시도하세요.",
                  "تعذّر تحميل التكاليف. حدّث لإعادة المحاولة.",
                )}</p>
              ) : (
                <>
                  <div className="fs-controls" role="status">
                    <strong>
                      {total[2] === "estimate"
                        ? t("Estimate", "추정액", "تقدير")
                        : t(
                            "Collected billed cost",
                            "수집된 청구 원가",
                            "التكلفة المفوترة المجمّعة",
                          )}
                    </strong>
                    <bdi className="fs-amount" dir="ltr" data-amount={total[3]}>
                      {amount(total[3])} {total[1]}
                    </bdi>
                  </div>
                  <p>
                    {t(
                      "Latest verified delivery for this window. Totals may change until close. This view does not issue customer invoices.",
                      "선택한 기간에 검증된 최신 원본 기준입니다. 마감 전 금액은 바뀔 수 있습니다. 이 화면에서는 고객 청구서를 발행하지 않습니다.",
                      "آخر دفعة تم التحقق منها للفترة المحددة. قد تتغير التكلفة حتى الإغلاق. لا تُصدر هذه الشاشة فواتير للعملاء.",
                    )}
                  </p>
                  <table className="fs-cost">
                    <thead>
                      <tr>
                        <th>{t("Service", "서비스", "الخدمة")}</th>
                        <th>
                          {money} ({total[1]})
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {rows.map((x) => (
                        <tr key={x.key[0] ?? ""}>
                          <th scope="row">
                            {x.key[0] || t("Unspecified", "미지정", "غير محدد")}
                          </th>
                          <td data-label={money}>
                            <bdi dir="ltr">{amount(x.sum)}</bdi>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  {!billing && total[2] !== "estimate" && detail?.evidence?.snapshot && (
                    <CostAssistant key={JSON.stringify([selection, record.start, record.revision, refresh, detail.evidence.snapshot])}
                      api={api} csrf={csrf} demo={demo} l={l} evidence={detail.evidence} />
                  )}
                </>
              )}
            </>
          )}
        </>
      )}
    </section>
    </>
  );
}
