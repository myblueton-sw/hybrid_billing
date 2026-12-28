import { useCallback, useEffect, useRef, useState } from "react";
import type { Locale } from "../shared/types";
import { text } from "../shared/copy";
import { Button, RefreshButton } from "../shared/controls/Button";
import { useSelectedTabInView } from "../shared/tabs/selected-tab";
import { Lead, Ratio } from "./PortfolioFacts";
import { DemoFocus } from "./DemoFocus";
import "./focus-cycle.css";

export const cyclePaths: Record<string, string> = {
  U01: "home",
  U02: "closing",
  S02: "onboarding",
  S01: "connections",
  S03: "imports",
  S04: "source-data",
  B03: "allocations",
  B08: "billing-runs",
  I01: "invoices",
};
type Totals = {
  Cost: number;
  Checkout: number;
  Insights: number;
  Missing: number;
  Estimate: number;
  Usage: number;
};
type Line = Totals & {
  ID: string;
  Name: string;
  Account: string;
  Grant: string;
  Version: string;
  Guide: string;
  Status: string;
  Target: string;
  Digest: string;
  Days: number;
  Rows: number;
  Received: number;
  Unit: string;
};
type Month = Totals & {
  Period: string;
  Count: number;
  Billed: number;
  Unmapped: number;
  Rows: number;
  Lines: Line[];
  Digest: string;
  Number: string;
  IssueDigest: string;
  IssuedAt: string;
  Due: string;
};
type Book = {
  Months: Month[];
  Revision: number;
  Pending: number;
  Paused: boolean;
};
type Props = {
  l: Locale;
  csrf: string;
  screen: string;
  params: URLSearchParams;
  onState: (value: string, items: string[]) => void;
};
const usd = (n: number) =>
  (n / 100).toLocaleString("en-US", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });
const sum = (n: number) => <bdi dir="ltr">{usd(n)} USD</bdi>;
const serviceTitle = (x: Line) => (
  <>
    <bdi>{x.Name}</bdi>
    <small>
      <bdi dir="ltr">
        {x.Account} · v{x.Version}
      </bdi>
    </small>
  </>
);

export function FocusCycle({ l, csrf, screen, params, onState }: Props) {
  const t = (en: string, ko: string, ar: string) => text(l, en, ko, ar);
  const [book, setBook] = useState<Book>();
  const nav = useRef<HTMLElement>(null);
  useSelectedTabInView(nav, screen + String(!!book));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [filter, setFilter] = useState("");
  const active = useRef<AbortController | null>(null);
  const load = useCallback(
    async (command?: object) => {
      active.current?.abort();
      const ac = new AbortController();
      active.current = ac;
      setBusy(!!command);
      try {
        const response = await fetch("/api/v1/demo/focus-cycle", {
          method: command ? "POST" : "GET",
          headers: {
            "X-HB-Client": "console",
            "X-CSRF-Token": csrf,
            "Content-Type": "application/json",
          },
          body: command ? JSON.stringify(command) : undefined,
          cache: "no-store",
          signal: ac.signal,
        });
        if (!response.ok) throw new Error(String(response.status));
        const next: Book = await response.json();
        if (!ac.signal.aborted) {
          setBook(next);
          setError("");
        }
      } catch (e) {
        if (!ac.signal.aborted) {
          setBook(undefined);
          setError(e instanceof Error ? e.message : "failed");
        }
      } finally {
        if (!ac.signal.aborted) setBusy(false);
      }
    },
    [csrf],
  );
  useEffect(() => {
    void load();
    return () => active.current?.abort();
  }, [load]);
  useEffect(() => {
    if (!book?.Pending || book.Paused || busy) return;
    const timer = window.setTimeout(() => void load(), 1400);
    return () => window.clearTimeout(timer);
  }, [book, busy, load]);
  const refresh = (
    <RefreshButton busy={busy} onClick={() => void load()}>
      {t("Refresh", "새로 고침", "تحديث")}
    </RefreshButton>
  );
  if (!book)
    return error ? (
      <div role="alert">
        {error === "409"
          ? t(
              "The data changed. Refresh before continuing.",
              "데이터가 변경됐습니다. 새로 고침 후 다시 확인하세요.",
              "تغيّرت البيانات. حدّث الصفحة للمتابعة.",
            )
          : t(
              "Unable to load this demo. Sign in directly as a demo administrator and retry.",
              "데이터를 불러오지 못했습니다. 데모 관리자로 직접 로그인한 뒤 다시 시도하세요.",
              "تعذّر التحميل. سجّل الدخول مباشرةً كمسؤول تجريبي وأعِد المحاولة.",
            )}{" "}
        {refresh}
      </div>
    ) : (
      <p role="status">
        {t("Loading costs…", "비용을 불러오는 중…", "جارٍ تحميل التكاليف…")}
      </p>
    );
  const m =
    book.Months.find((x) => x.Period === params.get("cycle-month")) ??
    book.Months[1];
  const home = screen === "U01" || screen === "U02",
    source = ["S01", "S02", "S03"].includes(screen),
    mapping = screen === "B03",
    billing = screen === "B08",
    invoice = screen === "I01",
    costs = screen === "S04";
  const back = new URLSearchParams();
  for (const key of ["portfolio", "returnMonth"]) {
    const value = params.get(key);
    if (value) back.set(key, value);
  }
  const path = (id: string, month = m.Period) =>
    "#/" + cyclePaths[id] + "?exercise=1&lang=" + l + "&cycle-month=" + month + (back.size ? "&" + back : "");
  const act = (Action: string, Provider = "", Target = "") => {
    if (!busy)
      void load({
        Revision: book.Revision,
        Action,
        Provider,
        Target,
        Period: ["map", "settle", "issue"].includes(Action) ? m.Period : "",
      });
  };
  const labels: Record<string, string> = {
    U01: t("Overview", "월별 요약", "ملخص شهري"),
    S02: t("Onboarding", "연결 설정", "الإعداد"),
    S01: t("Connections", "연결", "الاتصالات"),
    S03: t("Collection", "수집 내역", "الجمع"),
    S04: t("Costs", "비용 탐색기", "التكاليف"),
    B03: t("Allocation & Showback", "배분 · Showback", "التوزيع وعرض التكاليف"),
    B08: t("Settlement", "월 정산", "التسوية"),
    I01: t("Invoices", "청구서", "الفواتير"),
  };
  const targets: Record<string, string> = {
    auto: t("Automatic", "자동 매핑", "تلقائي"),
    checkout: "Checkout",
    insights: "Insights",
    shared: t("Shared 60/40", "공통 60/40", "مشترك 60/40"),
    unmapped: t("Unmapped", "미매핑", "غير مرتبط"),
  };
  const remaining = m.Lines.length - m.Count - book.Pending;
  const complete = (x: Month) => x.Count === x.Lines.length;
  const state = (x: Month) =>
    x.Number
      ? t("Issued", "발행 완료", "صدرت")
      : x.Digest
        ? t("Settled", "정산 완료", "تمت التسوية")
        : !complete(x)
          ? book.Paused
            ? t("Paused", "수집 일시 중지", "متوقف مؤقتًا")
            : book.Pending
              ? t("Collecting", "수집 중", "جارٍ الجمع")
              : t("Setup needed", "연결 필요", "يلزم الربط")
          : x.Unmapped
            ? t("Mapping needed", "매핑 필요", "يلزم الربط بالخدمة")
            : t("Ready to settle", "정산 가능", "جاهز للتسوية");
  const next = (x: Month) =>
    !complete(x) ? "S02" : x.Unmapped ? "B03" : x.Digest ? "I01" : "B08";
  const link = (id: string, label: string, month = m.Period) => (
    <a className="fc-next" href={path(id, month)}>
      {label}
    </a>
  );
  const step = (x: Month) =>
    link(
      next(x),
      x.Number
        ? x.Number
        : x.Digest
          ? t("Review invoice", "청구서 검토", "مراجعة الفاتورة")
          : labels[next(x)],
      x.Period,
    );
  const flow = ["U01", "S02", "S03", "S04", "B03", "B08", "I01"];
  const missing = t("Unallocated", "미배분", "غير موزع");
  const cost = t("Billed cost", "청구 비용", "التكلفة المفوترة");
  const service = t("Service", "서비스", "الخدمة");
  const model = t("Modeled", "모의 규격", "مُحاكى");
  const explanation = t(
    "Two months of simulated FOCUS exports. Connect once to collect January and February 2026 automatically.",
    "데모 서비스에 한 번 연결하면 2026년 1월과 2월 FOCUS 데이터를 자동 수집합니다.",
    "اربط الخدمات التجريبية مرة واحدة لجمع بيانات FOCUS لشهري يناير وفبراير 2026 تلقائيًا.",
  );
  const status = t("Status", "상태", "الحالة");
  const available = m.Lines.filter((x) => x.Received);
  const excluded = available.filter((x) => !x.Target);
  const ready = m.Lines.filter((x) => x.Target);
  const selectable = mapping ? ready : m.Lines;
  const shareTitle=t("Cost share","비용 비중","حصة التكلفة");
  const filterBox = (
    <label>
      {service}
      <select value={filter} onChange={(e) => setFilter(e.target.value)}>
        <option value="">
          {t("All services", "전체 서비스", "كل الخدمات")}
        </option>
        {selectable.map((x) => (
          <option key={x.ID} value={x.ID}>
            {x.Name}
          </option>
        ))}
      </select>
    </label>
  );
  const invoiceLabel = t(
    "Sample invoice · Non-statutory · No delivery or payment",
    "데모 청구서 · 법적 효력 없음 · 발송 및 결제 없음",
    "فاتورة تجريبية غير رسمية دون إرسال أو دفع",
  );
  const daysRows = t("Days / rows", "수집 일수 / 행", "الأيام / الصفوف");
  const mappingLabel = t("Mapping", "배분 기준", "التوزيع");
  const headings = [
    "Checkout",
    "Insights",
    ...(m.Digest ? [] : [missing]),
    cost + " (USD)",
  ];
  const selected = t("Selected", "선택됨", "محدد");
  const ledger = (x: Month) => (
    <div
      className="fc-ledger"
      aria-current={m.Period === x.Period ? "true" : undefined}
      data-month={x.Period}
      key={x.Period}
    >
      <div>
        <strong>
          <bdi>{x.Period}</bdi>
        </strong>
      </div>
      <span>
        {state(x)}
        <small>
          {x.Count} / {x.Lines.length} · {x.Rows.toLocaleString(l)}{" "}
          {t("rows", "행", "صف")}
        </small>
      </span>
      <div>
        <small>{missing}</small>
        {x.Billed ? sum(x.Missing) : "—"}
      </div>
      <div>
        <small>{cost}</small>
        <strong>{x.Billed ? sum(x.Cost) : "—"}</strong>
      </div>
      {x.Period === m.Period ? (
        <span className="fc-selection">{x.Number || selected}</span>
      ) : (
        <a className="fc-select" href={path(screen, x.Period)}>
          {x.Number || t("View month", "이 달 보기", "عرض الشهر")}
        </a>
      )}
    </div>
  );
  const summary = (
    <div className="fc-stats">
      {[
        [cost, m.Cost],
        ["Checkout", m.Checkout],
        ["Insights", m.Insights],
        [missing, m.Missing],
      ].map(([label, n]) => (
        <div key={label}>
          <small>{label}</small>
          <strong>{m.Billed ? sum(Number(n)) : "—"}</strong>
        </div>
      ))}
    </div>
  );
  const context = (
    <div className="fc-row">
      <div>
        <h2>
          <bdi>{m.Period}</bdi> ·{" "}
          {invoice
            ? m.Number ||
              t("Invoice preview", "청구서 미리보기", "معاينة الفاتورة")
            : state(m)}
        </h2>
        <p>
          Mirae Market · {m.Billed}{" "}
          {t("billable services", "개 서비스 정산 대상", "خدمة قابلة للفوترة")}{" "}
          ·{" "}
          {t(
            "At cost, no tax or markup",
            "원가 기준 · 세금 및 가산금 없음",
            "بسعر التكلفة دون ضرائب أو هامش",
          )}
        </p>
        {invoice && <strong className="fc-disclaimer">{invoiceLabel}</strong>}
        {m.Number && invoice && (
          <p>
            {t("Issued", "발행일", "تاريخ الإصدار")} <bdi>{m.IssuedAt}</bdi> ·{" "}
            {t("Due", "납부 기한", "الاستحقاق")} <bdi>{m.Due}</bdi>
          </p>
        )}
      </div>
      {invoice && m.Number ? (
        <Button onClick={() => window.print()}>
          {t("Print sample", "데모 명세 인쇄", "طباعة النموذج")}
        </Button>
      ) : mapping || billing || home ? (
        next(m) !== screen ? (
          <div className="fc-key-action">{step(m)}</div>
        ) : null
      ) : null}
    </div>
  );
  return (
    <section
      className="fc-cycle"
      data-cycle={screen}
      data-period={m.Period}
      aria-busy={busy}
    >
      <p className="fc-scope">{t("Collection lab · Separate sample ledger for January and February 2026","수집 실습 · 운영 홈과 별도로 관리하는 2026년 1~2월 데모 내역입니다.","تجربة جمع مستقلة لشهري يناير وفبراير 2026.")}</p>
      <div className="fc-row fc-controls">
        <nav
          ref={nav}
          aria-label={t("Billing workflow", "청구 절차", "خطوات الفوترة")}
        >
          {flow.map((id) => (
            <a
              key={id}
              aria-current={
                id === screen ||
                (id === "U01" && home) ||
                (id === "S02" && screen === "S01")
                  ? "page"
                  : undefined
              }
              href={path(id)}
            >
              {labels[id]}
            </a>
          ))}
        </nav>
        <div className="fc-actions">
          <label>
            {t("Month", "청구 월", "الشهر")}{" "}
            <select
              data-demo-period=""
              value={m.Period}
              onChange={(e) => {
                location.hash = path(screen, e.target.value);
              }}
            >
              {book.Months.map((x) => (
                <option value={x.Period} key={x.Period}>
                  {x.Period}
                </option>
              ))}
            </select>
          </label>
          {refresh}
        </div>
      </div>
      {(home || invoice) && (
        <div className="fc-months">
          <h2>
            {home
              ? t(
                  "Monthly service costs",
                  "월별 서비스 비용",
                  "تكاليف الخدمات الشهرية",
                )
              : t("Monthly invoices", "월별 청구서", "الفواتير الشهرية")}
          </h2>
          {book.Months.map(ledger)}
        </div>
      )}
      {home && !m.Count && (
        <div className="fc-row">
          <div>
            <h2>{t("Get started", "첫 수집 시작하기", "بدء الجمع")}</h2>
            <p>{explanation}</p>
            <p>
              {t(
                "Check the allocation, settle each month, then issue a sample invoice.",
                "수집 후 서비스별 배분을 확인하고 각 월을 정산하면 데모 청구서를 발행할 수 있습니다.",
                "تحقّق من توزيع التكاليف ثم سوِّ كل شهر وأصدر فاتورة تجريبية.",
              )}
            </p>
          </div>
          {step(m)}
        </div>
      )}
      {source && (
        <>
          <div className="fc-row">
            <Lead label={t("Billed cost across all services","전체 서비스 청구 비용","التكلفة المفوترة لجميع الخدمات")} value={m.Billed ? usd(m.Cost) : "—"} unit={m.Billed?"USD":""} hint={explanation}>
             <div aria-live="polite">{t("Collected services","수집한 서비스","الخدمات المجمعة")}<bdi>{m.Count} / {m.Lines.length}</bdi></div>
             <div>{t("Records","수집 행","السجلات")}<bdi>{m.Rows.toLocaleString(l)}</bdi></div>
            </Lead>
          </div>
          <div className="fc-row">
            {filterBox}
            <div className="fc-actions">
              <span className="pf-state">{state(m)}</span>

              {remaining > 0 && (
                <Button
                  variant="primary"
                  data-action="connect"
                  busy={busy}
                  onClick={() => act("connect", "all")}
                >
                  {m.Count || book.Pending
                    ? t("Connect remaining", "남은 서비스 연결", "ربط المتبقي")
                    : t("Connect all", "전체 연결", "ربط الكل")}{" "}
                  ({remaining})
                </Button>
              )}
              {!!book.Pending && (
                <Button
                  busy={busy}
                  data-action="pause"
                  onClick={() => act(book.Paused ? "resume" : "pause")}
                >
                  {book.Paused
                    ? t("Resume", "수집 재개", "استئناف")
                    : t("Pause", "일시 중지", "إيقاف مؤقت")}
                </Button>
              )}
              {complete(m) && link("S04", labels.S04)}
            </div>
          </div>
          <div className="fc-scroll">
            <table>
              <thead>
                <tr>
                  <th>{service}</th>
                  <th>{status}</th>
                  <th>{daysRows}</th>
                  <th>{shareTitle}</th>
                  <th>{cost} (USD)</th>
                </tr>
              </thead>
              <tbody>
                {m.Lines.filter((x) => !filter || x.ID === filter).sort((a,b)=> Number(Boolean(b.Target))-Number(Boolean(a.Target)) || b.Cost-a.Cost).map((x) => (
                  <tr key={x.ID} data-source={x.ID}>
                    <th scope="row">
                      <details>
                        <summary>{serviceTitle(x)}</summary>
                        <small>{x.Grant}</small>
                        {x.Guide && (
                          <a href={x.Guide} target="_blank" rel="noreferrer">
                            {t("Provider guide", "공식 가이드", "دليل المزوّد")}
                          </a>
                        )}
                        {x.Received > 0 && (
                          <small dir="ltr">
                            {new Date(x.Received * 1000)
                              .toISOString()
                              .slice(0, 16)
                              .replace("T", " ")}{" "}
                            UTC · {x.Digest.slice(0, 12)}
                          </small>
                        )}
                      </details>
                    </th>
                    <td data-label={status}>
                      {x.Status === "ready" ? (
                        <Button
                          busy={busy}
                          size="compact"
                          onClick={() => act("connect", x.ID)}
                        >
                          {t("Connect", "연결", "ربط")}
                        </Button>
                      ) : x.Received ? (
                        x.Target ? (
                          t("Collected", "수집 완료", "تم الجمع")
                        ) : x.ID === "coreweave" ? (
                          t("Usage only", "사용량만", "استخدام فقط")
                        ) : (
                          t("Estimate", "추정 비용", "تقدير")
                        )
                      ) : book.Paused ? (
                        state(m)
                      ) : (
                        t("Queued", "수집 대기", "قيد الانتظار")
                      )}
                    </td>
                    <td data-label={daysRows}>
                      <bdi>{x.Received ? x.Days + " / " + x.Rows : "—"}</bdi>
                    </td>
                    <td data-label={shareTitle}>{x.Target?<Ratio value={x.Cost} total={m.Cost}/>:"—"}</td>
                    <td data-label={cost + " (USD)"}>
                      <bdi>{x.Target ? usd(x.Cost) : "—"}</bdi>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
      {!home && !source && !m.Count && (
        <div className="fc-row">
          <p>{explanation}</p>
          {step(m)}
        </div>
      )}
      {!!m.Count && !source && (
        <>
          {context}
          {summary}
          {home && (
            <div className="fc-row">
              <h2>{t("Cost breakdown", "비용 구성", "تفاصيل التكلفة")}</h2>
              <div className="fc-actions">
                {link("S04", labels.S04)}
                {link("B03", labels.B03)}
              </div>
            </div>
          )}
          {home && (
            <div className="fc-ranking">
              {[...ready]
                .sort((a, b) => b.Cost - a.Cost)
                .slice(0, 5)
                .map((x) => (
                  <div key={x.ID}>
                    <bdi>{x.Name}</bdi>
                    <meter
                      min={0}
                      max={m.Cost}
                      value={x.Cost}
                      aria-label={x.Name}
                    />
                    {sum(x.Cost)}
                  </div>
                ))}
            </div>
          )}
          {!!excluded.length && (
            <div className="fc-notes">
              <strong>
                {t(
                  "Excluded from settlement",
                  "정산 제외",
                  "مستبعد من التسوية",
                )}
              </strong>
              {excluded.map((x) => (
                <span key={x.ID}>
                  {x.Name} ·{" "}
                  {x.ID === "coreweave" ? (
                    <bdi>
                      {x.Usage.toLocaleString(l)} {x.Unit}
                    </bdi>
                  ) : (
                    <>
                      {t("Estimate", "추정액", "تقدير")} {sum(x.Estimate)}
                    </>
                  )}
                </span>
              ))}
            </div>
          )}
          {costs && (
            <DemoFocus
              key={m.Period + "-" + m.Count}
              l={l}
              csrf={csrf}
              costs
              linkedPeriod={m.Period}
              onState={onState}
            />
          )}
          {(mapping || billing || invoice) && (
            <>
              {mapping && (
                <div className="fc-row">
                  <div>
                    <h2>
                      {t(
                        "Service mapping & Showback",
                        "서비스 매핑 · Showback",
                        "ربط الخدمات وعرض التكاليف",
                      )}
                    </h2>
                    <p>
                      {m.Digest
                        ? t(
                            "Settlement locked the mappings for this month.",
                            "정산이 완료되어 이 달의 매핑은 변경할 수 없습니다.",
                            "أُقفلت روابط هذا الشهر بعد التسوية.",
                          )
                        : t(
                            "Automatic mapping uses the project or tag, then the account default. Shared splits costs 60% to Checkout and 40% to Insights. Changes save immediately for this month.",
                            "프로젝트나 태그가 없으면 계정 기본값으로 자동 배분합니다. 공통 배분은 Checkout 60%, Insights 40%입니다. 변경한 매핑은 이 달에 바로 저장됩니다.",
                            "يعتمد التوزيع التلقائي على المشروع أو الوسم، ثم الإعداد الافتراضي للحساب. يوزّع الخيار المشترك 60% على Checkout و40% على Insights. تُحفظ التغييرات لهذا الشهر فورًا.",
                          )}
                    </p>
                  </div>
                  {filterBox}
                </div>
              )}
              {(billing || invoice) && !m.Number && (
                <div className="fc-row">
                  <p>
                    {!complete(m)
                      ? t(
                          "Collect all services before settling.",
                          "전체 서비스를 수집한 뒤 정산하세요.",
                          "اجمع كل الخدمات قبل التسوية.",
                        )
                      : m.Unmapped
                        ? t(
                            "Map all unallocated costs first.",
                            "미매핑 서비스를 먼저 배분하세요.",
                            "وزّع التكاليف غير المرتبطة أولًا.",
                          )
                        : m.Digest
                          ? t(
                              "The settlement is frozen. Demo roles handle approval and issuance.",
                              "정산 금액이 확정됐습니다. 데모 역할로 승인과 발행을 처리합니다.",
                              "ثُبّت المبلغ. تُحاكى الموافقة والإصدار بأدوار تجريبية.",
                            )
                          : t(
                              "Settlement locks the amounts and mappings for this month.",
                              "정산하면 이 달의 금액과 매핑이 확정됩니다.",
                              "تثبّت التسوية مبالغ هذا الشهر وروابطه.",
                            )}
                  </p>
                  {next(m) !== screen && invoice ? (
                    <div className="fc-key-action">{step(m)}</div>
                  ) : (
                    next(m) === screen && (
                      <Button
                        variant="primary"
                        busy={busy}
                        data-action={invoice ? "issue" : "settle"}
                        onClick={() => act(invoice ? "issue" : "settle")}
                      >
                        {sum(m.Cost)} ·{" "}
                        {invoice
                          ? t(
                              "Issue sample",
                              "데모 청구서 발행",
                              "إصدار النموذج",
                            )
                          : t(
                              "Confirm settlement",
                              "정산 확정",
                              "تأكيد التسوية",
                            )}
                      </Button>
                    )
                  )}
                </div>
              )}
              {m.Digest && (
                <details className="fc-trace">
                  <summary>
                    {t("Source trace", "정산 근거", "مصدر التسوية")}
                  </summary>
                  <p>
                    {t("Settlement", "정산", "التسوية")} · <bdi>{m.Digest}</bdi>
                  </p>
                  {m.IssueDigest && (
                    <p>
                      {t("Invoice", "청구서", "الفاتورة")} ·{" "}
                      <bdi>{m.IssueDigest}</bdi>
                    </p>
                  )}
                </details>
              )}
              <div className="fc-scroll">
                <table>
                  <thead>
                    <tr>
                      <th>{service}</th>
                      {mapping && <th>{mappingLabel}</th>}
                      <th>Checkout</th>
                      <th>Insights</th>
                      {!m.Digest && <th>{missing}</th>}
                      <th>{cost} (USD)</th>
                    </tr>
                  </thead>
                  <tbody>
                    {ready
                      .filter((x) => !mapping || !filter || filter === x.ID)
                      .map((x) => (
                        <tr key={x.ID} data-charge={x.ID}>
                          <th scope="row">
                            <details>
                              <summary>
                                {serviceTitle(x)}
                                {["ovh", "grafana"].includes(x.ID) && (
                                  <small>{model}</small>
                                )}
                              </summary>
                              <small dir="ltr">{x.Digest}</small>
                            </details>
                          </th>
                          {mapping && (
                            <td data-label={mappingLabel}>
                              {m.Digest ? (
                                targets[x.Target]
                              ) : (
                                <select
                                  aria-label={x.Name + " · " + labels.B03}
                                  value={x.Target}
                                  disabled={busy}
                                  onChange={(e) =>
                                    act("map", x.ID, e.target.value)
                                  }
                                >
                                  {Object.entries(targets).map(
                                    ([value, label]) => (
                                      <option key={value} value={value}>
                                        {label}
                                      </option>
                                    ),
                                  )}
                                </select>
                              )}
                            </td>
                          )}
                          {[
                            x.Checkout,
                            x.Insights,
                            ...(m.Digest ? [] : [x.Missing]),
                            x.Cost,
                          ].map((n, i) => (
                            <td data-label={headings[i]} key={i}>
                              <bdi>{usd(n)}</bdi>
                            </td>
                          ))}
                        </tr>
                      ))}
                  </tbody>
                  {(!filter || !mapping) && (
                    <tfoot>
                      <tr>
                        <th scope="row">
                          {t("Total", "합계", "الإجمالي")} · USD
                        </th>
                        {mapping && <td />}
                        {[
                          m.Checkout,
                          m.Insights,
                          ...(m.Digest ? [] : [m.Missing]),
                          m.Cost,
                        ].map((n, i) => (
                          <td data-label={headings[i]} key={i}>
                            <bdi>{usd(n)}</bdi>
                          </td>
                        ))}
                      </tr>
                    </tfoot>
                  )}
                </table>
              </div>
            </>
          )}
        </>
      )}
      <footer>
        <a href={path(screen) + "&practice=1"}>
          {t("Open separate exercises", "다른 실습 열기", "فتح تمارين منفصلة")}
        </a>
      </footer>
    </section>
  );
}
