import { createPortal } from "react-dom";
import { useEffect, useState } from "react";
import type { Locale } from "../shared/types";
import { Button, RefreshButton } from "../shared/controls/Button";
import { Dialog } from "../shared/dialog/Dialog";
import {
  format,
  portfolioHeaders,
  tr,
  type Translator,
  type View,
} from "./portfolio-model";
import "./recurring-invoices.css";

type Cohort = { Count: number; Cents: number };
type Rule = {
  Cohort?: Cohort;
  Operator?: string;
  Contract: string;
  Mode: string;
  First: string;
  Last: string;
  Day: number;
  Hour: number;
  Minute: number;
};
type Result = {
  Month: string;
  Contract: string;
  Account: string;
  Number: string;
  Status: string;
  Entry: string;
  Charge: number;
};
type Book = {
  Manual?: Record<string, Cohort>;
  LedgerVersion?: string;
  Version: string;
  Periods: string[];
  Pending: Rule | null;
  Reviewer: boolean;
  Rules: Record<string, Rule> | null;
  Customers: Record<string, string>;
  Results: Result[] | null;
  Locked: string[] | null;
};
type Props = { onAvailable?: (ok:boolean) => void; l: Locale; csrf: string; reload?: () => void; month?: string };
const path = "/api/v1/demo/portfolio";
const pad = (n: number) => String(n).padStart(2, "0");
const time = (r: Rule) => pad(r.Hour) + ":" + pad(r.Minute);
const clean = (r: Rule): Rule => ({
  Contract: r.Contract,
  Mode: r.Mode,
  First: r.Mode === "monthly" || r.Mode === "manual" ? r.First : "",
  Last: r.Mode === "monthly" || r.Mode === "manual" ? r.Last : "",
  Day: r.Mode === "monthly" ? r.Day : 0,
  Hour: r.Mode === "monthly" ? r.Hour : 0,
  Minute: r.Mode === "monthly" ? r.Minute : 0,
});
const summary = (t: Translator, r?: Rule) =>
  !r ? (
    t("Off", "사용 안 함", "متوقف")
  ) : r.Mode === "manual" && r.Cohort ? (
    <span className="recurring-period">
      <bdi>{r.First}</bdi>
      {t(
        "Manual invoices to Odoo",
        "수동 발행분 Odoo 전송",
        "إرسال الفواتير اليدوية إلى Odoo",
      )}{" "}
      <bdi dir="ltr">
        {r.Cohort.Count.toLocaleString()} · {format(r.Cohort.Cents)} USD
      </bdi>
    </span>
  ) : r.Mode === "exclude" ? (
    t("Off", "발행 제외", "مستثنى")
  ) : r.Mode === "inherit" ? (
    t("Use default", "기본 일정 적용", "الجدول الافتراضي")
  ) : (
    <span className="recurring-period">
      <bdi dir="ltr">
        {r.First === r.Last ? r.First : r.First + " – " + r.Last}
      </bdi>
      <span>
        {t("Day ", "매월 ", "يوم ")}
        {r.Day}
        {t("", "일", "")}
      </span>
      <bdi dir="ltr">{time(r)} UTC</bdi>
    </span>
  );

export function RecurringInvoices({ l, csrf, reload, month, onAvailable }: Props) {
  const t = tr(l);
  const [open, setOpen] = useState(false);
  const [available, enable] = useState(false);
  useEffect(() => {
    const c = new AbortController();
    fetch(path + "?recurring=1", {
      headers: portfolioHeaders(csrf),
      cache: "no-store",
      redirect: "error",
      signal: c.signal,
    })
      .then((r) => {
        if (!c.signal.aborted) { enable(r.ok); onAvailable?.(r.ok); }
      })
      .catch(() => { if (!c.signal.aborted) onAvailable?.(false); });
    return () => c.abort();
  }, [csrf, onAvailable]);
  if (!available) return null;
  const title = t(
    "Invoice schedules and Odoo",
    "자동 발행 및 Odoo 전송",
    "جدولة الفواتير والإرسال إلى Odoo",
  );
  return (
    <>
      <Button
        size="compact"
        data-recurring="open"
        onClick={() => setOpen(true)}
      >
        {title}
      </Button>
      {open &&
        createPortal(
          <Schedule
            l={l}
            csrf={csrf}
            title={title}
            month={month}
            close={() => {
              setOpen(false);
              reload?.();
            }}
          />,
          document.body,
        )}
    </>
  );
}

function Schedule({
  l,
  csrf,
  title,
  month,
  close,
}: Props & { title: string; close: () => void }) {
  const t = tr(l);
  const [book, set] = useState<Book>();
  const [busy, wait] = useState(false);
  const [failed, fail] = useState(false);
  const [tab, show] = useState("schedule");
  const results = tab === "results";
  const [period, selectPeriod] = useState(month ?? "");
  const filters = useReceiptFilters(csrf);
  const [asOf, setAsOf] = useState("");
  const monthRows = (book?.Results ?? []).filter(
    (r) => !period || r.Month === period,
  );
  useEffect(() => {
    if (
      !results ||
      busy ||
      failed ||
      !book ||
      !monthRows.some((r) => r.Status !== "posted")
    )
      return;
    const timer = window.setInterval(() => {
      if (!document.hidden) void request();
    }, 5000);
    return () => window.clearInterval(timer);
  }, [results, busy, book, failed, period]);
  const [selected, choose] = useState("*");
  async function request(Action?: string, r?: Rule) {
    if (busy) return;
    wait(true);
    fail(false);
    try {
      const res = await fetch(path + (Action ? "" : "?recurring=1"), {
        method: Action ? "POST" : "GET",
        headers: portfolioHeaders(csrf),
        cache: "no-store",
        redirect: "error",
        body: r
          ? JSON.stringify({
              Action,
              Version: book?.Version,
              Schedule: clean(r),
            })
          : undefined,
      });
      if (!res.ok) throw Error();
      const next = (await res.json()) as Book;
      if (!next.Version) throw Error();
      set(next);
      setAsOf(new Date().toISOString().slice(11, 19));
    } catch {
      fail(true);
    } finally {
      wait(false);
    }
  }
  useEffect(() => {
    void request();
  }, []);
  const all = t("All contracts", "전체 계약", "كل العقود");
  const p = book?.Pending;
  const rules = book?.Rules ?? {};
  const changes = Object.values(rules).filter((r) => r.Contract !== "*");
  const count = Object.keys(book?.Customers ?? {}).length;
  const contracts = Object.keys(book?.Customers ?? {}).reduce(
    (n, id) => n + 1 + (Number(id.slice(1)) % 3),
    0,
  );
  return (
    <Dialog
      title={title}
      titleId="recurring-title"
      className={
        book?.Reviewer
          ? "recurring-dialog recurring-review"
          : "recurring-dialog"
      }
      dir={l === "ar" ? "rtl" : "ltr"}
      size="large"
      l={l}
      onClose={close}
      footer={<Button onClick={close}>{t("Close", "닫기", "إغلاق")}</Button>}
      headerEnd={
        <RefreshButton
          blocked={busy}
          data-recurring="refresh"
          onClick={() => request()}
        >
          {t("Refresh", "새로 고침", "تحديث")}
        </RefreshButton>
      }
    >
      <div className="recurring-body">
        {failed && (
          <div role="alert">
            {t(
              "Could not verify changes. Refresh before trying again.",
              "변경 결과를 확인하지 못했습니다. 새로 고침 후 다시 시도하세요.",
              "تعذر التحقق من التغييرات. حدّث الصفحة قبل المحاولة مجددًا.",
            )}
          </div>
        )}
        {book && (
          <>
            {!book.Reviewer && (
              <div className="recurring-row recurring-tabs">
                <Button
                  aria-pressed={tab === "schedule"}
                  variant={tab === "schedule" ? "primary" : "secondary"}
                  onClick={() => show("schedule")}
                >
                  {t("Schedules", "발행 일정", "الجداول")}
                </Button>
                <Button
                  aria-pressed={tab === "manual"}
                  data-recurring="manual"
                  onClick={() => show("manual")}
                >
                  {t("Manual invoices", "수동 발행분", "الفواتير اليدوية")}
                </Button>
                <Button
                  aria-pressed={results}
                  data-recurring="results"
                  variant={results ? "primary" : "secondary"}
                  onClick={() => show("results")}
                >
                  {t("Odoo results", "Odoo 처리 결과", "نتائج Odoo")} ·{" "}
                  {monthRows.length.toLocaleString()}
                </Button>
              </div>
            )}
            {tab === "manual" ? (
              <section className="recurring-block">
                <h3>
                  {t(
                    "Send issued invoices to Odoo",
                    "발행된 청구서 Odoo 전송",
                    "إرسال الفواتير الصادرة إلى Odoo",
                  )}
                </h3>
                <p>
                  {t(
                    "All manual invoices for the selected month. A second administrator approves the transfer. No invoices are reissued.",
                    "해당 월의 수동 발행분 전체를 다른 관리자 승인 후 전송합니다. 청구서는 다시 발행하지 않습니다.",
                    "تشمل العملية جميع الفواتير اليدوية للشهر المحدد بعد موافقة مسؤول آخر، دون إعادة إصدارها.",
                  )}
                </p>
                {p && (
                  <p role="status">
                    {t("Awaiting approval", "승인 대기", "بانتظار الاعتماد")} ·{" "}
                    {summary(t, p)}
                  </p>
                )}
                {Object.entries(book.Manual ?? {}).map(([m, c]) => (
                  <div className="recurring-row" key={m}>
                    <strong>
                      <bdi>{m}</bdi>
                    </strong>
                    <span>
                      {t("Invoices", "청구서", "الفواتير")}{" "}
                      {c.Count.toLocaleString()}
                    </span>
                    <strong>
                      <bdi dir="ltr">{format(c.Cents)} USD</bdi>
                    </strong>
                    {!p && (
                      <Button
                        data-handoff={m}
                        variant="primary"
                        blocked={busy || failed}
                        onClick={() =>
                          request("propose", {
                            Contract: "*",
                            Mode: "manual",
                            First: m,
                            Last: m,
                            Day: 0,
                            Hour: 0,
                            Minute: 0,
                          })
                        }
                      >
                        {t("Request transfer", "전송 승인 요청", "طلب الإرسال")}{" "}
                        · {m}
                      </Button>
                    )}
                  </div>
                ))}
                {!book.Manual && (
                  <p>
                    {t(
                      "No months awaiting transfer.",
                      "전송 대기 중인 월이 없습니다.",
                      "لا توجد أشهر بانتظار الإرسال.",
                    )}
                  </p>
                )}
              </section>
            ) : results ? (
              <>
                <div className="recurring-row">
                  <label>
                    {t("Billing month", "청구 월", "شهر الفوترة")}{" "}
                    <select
                      dir="ltr"
                      value={period}
                      onChange={(e) => {
                        selectPeriod(e.target.value);
                        filters.update({ page: 0 });
                      }}
                    >
                      <option value="">
                        {t("All months", "전체 기간", "كل الأشهر")}
                      </option>
                      {book.Periods.map((m) => (
                        <option key={m}>{m}</option>
                      ))}
                    </select>
                  </label>
                  <AsOf t={t} value={asOf} />
                </div>
                <Receipts
                  filters={filters}
                  t={t}
                  book={{
                    ...book,
                    Results: monthRows,
                  }}
                />
              </>
            ) : (
              <>
                {p?.Mode !== "manual" && (
                  <section className="recurring-block">
                    <strong>
                      {t(
                        "Applied default",
                        "적용 중인 기본 일정",
                        "الجدول الافتراضي المعتمد",
                      )}{" "}
                      · <span>{summary(t, rules["*"])}</span>
                    </strong>
                    {!book.Reviewer && (
                      <div>
                        {t("Customers", "고객", "العملاء")}{" "}
                        {count.toLocaleString()} ·{" "}
                        {t("Contracts", "계약", "العقود")}{" "}
                        {contracts.toLocaleString()} ·{" "}
                        {t("Overrides", "예외 계약", "الاستثناءات")}{" "}
                        {changes.length}
                      </div>
                    )}
                  </section>
                )}
                {p ? (
                  <section className="recurring-block" data-recurring="pending">
                    <h3>
                      {p.Mode === "manual"
                        ? t(
                            "Odoo transfer · pending approval",
                            "Odoo 전송 · 승인 대기",
                            "إرسال إلى Odoo بانتظار الاعتماد",
                          )
                        : t(
                            "Proposed schedule · pending approval",
                            "변경 요청 · 승인 대기",
                            "الجدول المقترح بانتظار الاعتماد",
                          )}
                    </h3>
                    <strong>
                      <bdi>{p.Contract === "*" ? all : p.Contract}</bdi> ·{" "}
                      <span>{summary(t, p)}</span>
                    </strong>
                    <span>
                      {t("Requested by", "요청자", "مقدم الطلب")}{" "}
                      <bdi>{p.Operator}</bdi> ·{" "}
                      {t("Approver", "승인 담당자", "المعتمد")}{" "}
                      <bdi>sample-admin-2</bdi>
                    </span>
                    {book.Reviewer ? (
                      <div className="recurring-row">
                        <Button
                          variant="primary"
                          blocked={busy || failed}
                          data-recurring="approve"
                          onClick={() => request("approve", p)}
                        >
                          {p.Mode === "manual"
                            ? t(
                                "Approve transfer",
                                "전송 승인",
                                "اعتماد الإرسال",
                              )
                            : t(
                                "Approve schedule",
                                "일정 승인",
                                "اعتماد الجدول",
                              )}
                        </Button>
                        <Button
                          blocked={busy || failed}
                          data-recurring="reject"
                          onClick={() => request("reject", p)}
                        >
                          {t("Reject", "반려", "رفض")}
                        </Button>
                      </div>
                    ) : (
                      <p>
                        {t(
                          "Another administrator must approve in the approval inbox.",
                          "승인함에서 다른 관리자의 승인이 필요합니다.",
                          "يلزم اعتماد مسؤول آخر من صندوق الاعتماد.",
                        )}
                        <a
                          href={
                            "#/approvals?practice=1&portfolio=msp&lang=" +
                            l +
                            "&returnMonth=" +
                            (month ?? "2026-02")
                          }
                        >
                          {t("Approval inbox", "승인함", "صندوق الاعتماد")} ›
                        </a>
                      </p>
                    )}
                  </section>
                ) : book.Reviewer ? (
                  <div role="status">
                    {t(
                      "No pending requests",
                      "승인 대기 중인 요청이 없습니다.",
                      "لا توجد طلبات معلقة",
                    )}
                  </div>
                ) : (
                  <Editor
                    key={book.Version + selected}
                    book={book}
                    t={t}
                    selected={selected}
                    blocked={busy || failed}
                    submit={(r) => request("propose", r)}
                  />
                )}
                {p?.Mode !== "manual" && (
                  <p>
                    {t(
                      "Only unissued accounts in closed months are eligible. Overdue invoices run after approval. Finance posts each draft in Odoo.",
                      "마감한 달의 미발행 계정만 대상입니다. 발행일이 지났으면 승인 후 발행합니다. 전표는 Odoo에서 재무 담당자가 확정합니다.",
                      "للحسابات غير المفوترة في الأشهر المقفلة فقط. تصدر الفواتير المتأخرة بعد الاعتماد ويرحّل المسؤول المالي المسودات في Odoo.",
                    )}
                  </p>
                )}
                {!book.Reviewer && !!changes.length && (
                  <details>
                    <summary>
                      {t(
                        "Contract overrides",
                        "계약별 예외",
                        "استثناءات العقود",
                      )}{" "}
                      · {changes.length}
                    </summary>
                    {changes.map((r) => (
                      <div key={r.Contract} className="recurring-row">
                        <Button
                          size="compact"
                          onClick={() => choose(r.Contract)}
                        >
                          {r.Contract}
                        </Button>
                        <span>{summary(t, r)}</span>
                      </div>
                    ))}
                  </details>
                )}
              </>
            )}
          </>
        )}
      </div>
    </Dialog>
  );
}

function Editor({
  book,
  t,
  selected,
  blocked,
  submit,
}: {
  book: Book;
  t: Translator;
  selected: string;
  blocked: boolean;
  submit: (r: Rule) => void;
}) {
  const [search, find] = useState(selected === "*" ? "" : selected);
  const [review, preview] = useState(false);
  const [r, set] = useState<Rule>(
    book.Rules?.[selected] ?? {
      Contract: selected,
      Mode: "monthly",
      Day: 1,
      Hour: 9,
      Minute: 0,
      First: book.Periods.at(-1)!,
      Last: book.Periods.at(-1)!,
    },
  );
  const all = t("All contracts", "전체 계약", "كل العقود");
  const mode = r.Mode === "monthly";
  const contract = r.Contract;
  const matches = Object.entries(book.Customers)
    .flatMap(([id, name]) =>
      Array.from({ length: 1 + (Number(id.slice(1)) % 3) }, (_, i) => [
        id + "-0" + (i + 1),
        name,
      ]),
    )
    .filter(([id, name]) =>
      (id + " " + name).toLowerCase().includes(search.trim().toLowerCase()),
    );
  const eligible =
    book.Locked?.filter((m) => m >= r.First && m <= r.Last) ?? [];
  const target =
    contract === "*"
      ? all
      : contract + " · " + book.Customers[contract.split("-")[0]];
  const valid =
    contract !== "" &&
    (!mode || (r.First <= r.Last && r.Hour >= 0 && r.Minute >= 0));
  const update = (v: Partial<Rule>) => set({ ...r, ...v });
  const select = (id: string) =>
    set(book.Rules?.[id] ?? { ...r, Contract: id, Mode: "monthly" });
  if (review)
    return (
      <section className="recurring-block" data-recurring="review">
        <h3>{t("Review change", "변경 내용 확인", "مراجعة التغيير")}</h3>
        <strong>
          <bdi>{target}</bdi>
        </strong>
        <span>{summary(t, r)}</span>
        {mode && (
          <span>
            {t(
              "Closed months with unissued accounts",
              "미발행 계정이 있는 마감 월",
              "أشهر مقفلة بحسابات غير مفوترة",
            )}{" "}
            · <bdi dir="ltr">{eligible.join(", ") || "—"}</bdi>
          </span>
        )}
        <div className="recurring-row">
          <Button
            variant="primary"
            data-recurring="propose"
            blocked={blocked}
            onClick={() => submit(r)}
          >
            {t("Request approval", "승인 요청", "طلب الاعتماد")}
          </Button>
          <Button onClick={() => preview(false)}>
            {t("Back", "이전", "رجوع")}
          </Button>
        </div>
      </section>
    );
  return (
    <section className="recurring-block">
      <div className="recurring-fields">
        <label>
          {t(
            "Customer or contract",
            "고객명 또는 계약 번호",
            "العميل أو رقم العقد",
          )}
          <input
            type="search"
            name="lookup"
            value={search}
            onChange={(e) => {
              find(e.target.value);
              select(e.target.value ? "" : "*");
            }}
          />
        </label>
        <label>
          {t("Apply to", "적용 대상", "نطاق التطبيق")}
          <select
            name="target"
            value={contract}
            onChange={(e) => select(e.target.value)}
          >
            {search ? (
              <option value="">
                {t("Choose contract", "계약 선택", "اختر العقد")}
              </option>
            ) : (
              <option value="*">{all}</option>
            )}
            {matches.slice(0, 60).map(([id, name]) => (
              <option key={id} value={id}>
                {id} · {name}
              </option>
            ))}
          </select>
        </label>
        <label>
          {t("Schedule", "발행 방식", "الجدول")}
          <select
            name="mode"
            value={r.Mode}
            onChange={(e) =>
              update({
                Mode: e.target.value,
                First: r.First || book.Periods.at(-1)!,
                Last: r.Last || book.Periods.at(-1)!,
                Day: r.Day || 1,
              })
            }
          >
            <option value="monthly">
              {t("Monthly", "매월 발행", "شهريًا")}
            </option>
            <option value="exclude">{t("Off", "발행 제외", "إيقاف")}</option>
            {contract !== "*" && (
              <option value="inherit">
                {t("Use default", "기본 일정 적용", "الجدول الافتراضي")}
              </option>
            )}
          </select>
        </label>
      </div>
      {search && matches.length > 60 && (
        <small>
          {t(
            "First 60 matches. Refine your search.",
            "상위 60건입니다. 검색어를 더 입력하세요.",
            "أول 60 نتيجة. حدد البحث أكثر.",
          )}
        </small>
      )}
      {mode && (
        <div className="recurring-fields recurring-dates">
          {(["First", "Last"] as const).map((k) => (
            <label key={k}>
              {k === "First"
                ? t("First billing month", "첫 청구 월", "أول شهر فوترة")
                : t("Last billing month", "마지막 청구 월", "آخر شهر فوترة")}
              <select
                dir="ltr"
                name={k}
                value={r[k]}
                onChange={(e) => update({ [k]: e.target.value })}
              >
                {book.Periods.map((m) => (
                  <option key={m}>{m}</option>
                ))}
              </select>
            </label>
          ))}
          <label>
            {t(
              "Day next month",
              "다음 달 발행일",
              "يوم الإصدار في الشهر التالي",
            )}
            <select
              name="day"
              dir="ltr"
              value={r.Day}
              onChange={(e) => update({ Day: Number(e.target.value) })}
            >
              {Array.from({ length: 31 }, (_, i) => (
                <option key={i}>{i + 1}</option>
              ))}
            </select>
          </label>
          <label>
            {t("Time", "발행 시각", "الوقت")} (UTC)
            <input
              dir="ltr"
              type="time"
              value={r.Hour < 0 ? "" : time(r)}
              onChange={(e) => {
                const [Hour, Minute] = e.target.value.split(":").map(Number);
                update({
                  Hour: e.target.value ? Hour : -1,
                  Minute: Minute ?? 0,
                });
              }}
            />
          </label>
        </div>
      )}
      {mode && r.First > r.Last && (
        <span role="alert">
          {t(
            "Check billing months",
            "청구 월 범위를 확인하세요.",
            "راجع أشهر الفوترة.",
          )}
        </span>
      )}
      <div className="recurring-row">
        <Button
          variant="primary"
          blocked={!valid || blocked}
          data-recurring="review"
          onClick={() => preview(true)}
        >
          {t("Review change", "변경 내용 확인", "مراجعة التغيير")}
        </Button>
      </div>
    </section>
  );
}

const emptyFilters = { q: "", status: "", page: 0 };
export function useReceiptFilters(scope: string) {
  const [state, set] = useState({ ...emptyFilters, scope });
  const current = state.scope === scope ? state : { ...emptyFilters, scope };
  return {
    ...current,
    update: (value: Partial<typeof emptyFilters>) =>
      set({ ...current, ...value }),
  };
}
export type ReceiptFilters = ReturnType<typeof useReceiptFilters>;

function Receipts({
  book,
  t,
  filters,
}: {
  book: Book;
  t: Translator;
  filters: ReceiptFilters;
}) {
  const { q, status, page, update } = filters;
  const go = (page: number) => update({ page });
  const labels: Record<string, string> = {
    missing: t("No receipt", "회신 없음", "لا يوجد إيصال"),
    queued: t("Queued", "전송 대기", "قيد الانتظار"),
    draft: t("Draft", "초안", "مسودة"),
    posted: t("Posted", "전기 완료", "مُرحّل"),
    reconcile: t("Check records", "대조 필요", "يلزم التحقق"),
  };
  const rows = (book.Results ?? []).filter(
    (r) =>
      (!status || r.Status === status) &&
      [
        r.Contract,
        r.Number,
        r.Entry,
        r.Account,
        r.Month,
        book.Customers[r.Contract.split("-")[0]],
      ]
        .join(" ")
        .toLowerCase()
        .includes(q.trim().toLowerCase()),
  );
  const posted = rows.filter((r) => r.Status === "posted");
  const sum = (items: Result[]) =>
    format(items.reduce((n, r) => n + r.Charge, 0));
  const metrics: [string, Result[]][] = [
    [t("Issued invoices", "청구서 발행", "الفواتير الصادرة"), rows],
    [t("Posted in Odoo", "Odoo 전기 완료", "رُحّل في Odoo"), posted],
    [
      t("Draft or queued", "초안·전송 대기", "مسودة أو قيد الانتظار"),
      rows.filter((r) => r.Status === "draft" || r.Status === "queued"),
    ],
    [
      t(
        "No receipt or mismatch",
        "회신 없음·대조 필요",
        "بلا إيصال أو غير مطابق",
      ),
      rows.filter((r) => r.Status === "missing" || r.Status === "reconcile"),
    ],
  ];
  const start =
    Math.min(page, Math.max(0, Math.ceil(rows.length / 10) - 1)) * 10;
  return (
    <>
      <div className="recurring-fields receipt-filters">
        <label>
          {t(
            "Customer, contract or number",
            "고객·계약·문서 번호",
            "العميل أو العقد أو الرقم",
          )}
          <input
            type="search"
            value={q}
            onChange={(e) => {
              update({ q: e.target.value, page: 0 });
            }}
          />
        </label>
        <label>
          {t("Odoo status", "Odoo 상태", "حالة Odoo")}
          <select
            name="status"
            value={status}
            onChange={(e) => {
              update({ status: e.target.value, page: 0 });
            }}
          >
            <option value="">{t("All", "전체", "الكل")}</option>
            {Object.entries(labels).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </select>
        </label>
        <Button data-recurring="reset" onClick={() => update(emptyFilters)}>
          {t("Clear filters", "상세 필터 초기화", "مسح المرشحات")}
        </Button>
      </div>
      <div className="receipt-metrics" role="status">
        {metrics.map(([label, items]) => (
          <div key={label}>
            <span>{label}</span>
            <strong>
              <bdi dir="ltr">
                {items.length.toLocaleString()} ·{" "}
                <span className="receipt-amount">{sum(items)} USD</span>
              </bdi>
            </strong>
          </div>
        ))}
      </div>
      {!rows.length && (
        <p>
          {t(
            "No matching issued invoices.",
            "조건에 맞는 발행 청구서가 없습니다.",
            "لا توجد فواتير صادرة مطابقة.",
          )}
        </p>
      )}
      {!!rows.length && (
        <div className="recurring-result recurring-head">
          <strong>
            {t("Customer · Account", "고객 · 계정", "العميل والحساب")}
          </strong>
          <strong>{t("Invoice", "청구서", "الفاتورة")}</strong>
          <strong>{t("Odoo entry", "Odoo 전표", "قيد Odoo")}</strong>
          <strong>{t("Amount", "청구액", "المبلغ")} (USD)</strong>
        </div>
      )}
      {rows.slice(start, start + 10).map((r) => (
        <article
          key={r.Number}
          className="recurring-result"
          data-state={r.Status}
        >
          <div data-label={t("Customer", "고객", "العميل")}>
            <strong>{book.Customers[r.Contract.split("-")[0]]}</strong>
            <bdi>
              <span>{r.Contract}</span> · <span>{r.Account}</span>
            </bdi>
          </div>
          <div data-label={t("Invoice", "청구서", "الفاتورة")}>
            <bdi>{r.Month}</bdi>
            <bdi dir="ltr">{r.Number}</bdi>
          </div>
          <div data-label={t("Odoo entry", "Odoo 전표", "قيد Odoo")}>
            <strong className="pf-state">{labels[r.Status]}</strong>
            <bdi dir="ltr">
              {r.Entry ||
                t("No number yet", "전표 번호 미부여", "لم يصدر رقم بعد")}
            </bdi>
          </div>
          <strong data-label={t("Amount", "청구액", "المبلغ")}>
            <bdi dir="ltr">
              {format(r.Charge)}
              <span className="receipt-unit"> USD</span>
            </bdi>
          </strong>
        </article>
      ))}
      {rows.length > 10 && (
        <div className="recurring-row">
          <Button blocked={!start} onClick={() => go(start / 10 - 1)}>
            {t("Previous", "이전", "السابق")}
          </Button>
          <select
            aria-label={t("Page", "페이지", "الصفحة")}
            value={start / 10 + 1}
            onChange={(e) => go(Number(e.target.value) - 1)}
          >
            {Array.from({ length: Math.ceil(rows.length / 10) }, (_, i) => (
              <option key={i}>{i + 1}</option>
            ))}
          </select>{" "}
          / {Math.ceil(rows.length / 10)}
          <Button
            blocked={start + 10 >= rows.length}
            onClick={() => go(start / 10 + 1)}
          >
            {t("Next", "다음", "التالي")}
          </Button>
        </div>
      )}
    </>
  );
}

function AsOf({ t, value }: { t: Translator; value: string }) {
  return (
    <small>
      {t("Last checked", "마지막 조회", "آخر تحقق")}{" "}
      <bdi dir="ltr">{value} UTC</bdi>
    </small>
  );
}

function useReceiptBook(csrf: string, poll: boolean) {
  const [book, set] = useState<Book>();
  const [asOf, stamp] = useState("");
  const [error, fail] = useState(false);
  const [tick, refresh] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    let timer: number | undefined;
    let initial = true;
    async function read() {
      try {
        if (!document.hidden || initial) {
          initial = false;
          const res = await fetch(path + "?recurring=1", {
            headers: portfolioHeaders(csrf),
            cache: "no-store",
            redirect: "error",
            signal: controller.signal,
          });
          if (!res.ok) throw Error();
          const next = (await res.json()) as Book;
          if (controller.signal.aborted) return;
          if (!next.Version) throw Error();
          set(next);
          stamp(new Date().toISOString().slice(11, 19));
          fail(false);
        }
        if (poll) timer = window.setTimeout(read, 10000);
      } catch {
        if (!controller.signal.aborted) {
          set(undefined);
          fail(true);
        }
      }
    }
    void read();
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [csrf, tick, poll]);
  return { book, asOf, error, reload: () => refresh((n) => n + 1) };
}

export function ScheduleInbox({ l, csrf }: Props) {
  const t = tr(l);
  const { book, reload } = useReceiptBook(csrf, true);
  const [open, toggle] = useState(false);
  if (!book) return null;
  const title =
    book.Pending?.Mode === "manual"
      ? t("Odoo transfer approval", "Odoo 전송 승인", "اعتماد الإرسال إلى Odoo")
      : t(
          "Invoice schedule approvals",
          "자동 발행 승인",
          "اعتماد جدول الفوترة",
        );
  const p = book.Pending;
  return (
    <section className="ops-context" data-inbox="recurring">
      <bdi>Mirae · MSP</bdi>
      <strong>{title}</strong>
      {p && p.Mode !== "manual" && (
        <strong>
          {t(
            "1 pending schedule",
            "승인 대기 1건",
            "جدول واحد بانتظار الاعتماد",
          )}
        </strong>
      )}
      {p ? (
        <>
          <bdi>
            {p.Contract === "*"
              ? t("All contracts", "전체 계약", "كل العقود")
              : p.Contract}
          </bdi>
          {summary(t, p)}
          <span>
            {t("Requested by", "요청자", "مقدم الطلب")} <bdi>{p.Operator}</bdi>
          </span>
        </>
      ) : (
        t("No pending schedules", "승인 대기 일정 없음", "لا جداول معلقة")
      )}
      <Button
        size="compact"
        data-recurring="inbox"
        onClick={() => toggle(true)}
      >
        {p
          ? t("Review request", "요청 검토", "مراجعة الطلب")
          : t("Review schedules", "일정 확인", "عرض الجداول")}
      </Button>
      {open &&
        createPortal(
          <Schedule
            l={l}
            csrf={csrf}
            title={title}
            close={() => {
              toggle(false);
              reload();
            }}
          />,
          document.body,
        )}
    </section>
  );
}

export function LedgerReceipts({
  l,
  csrf,
  data,
  refreshLedger,
  filters,
}: {
  filters: ReceiptFilters;
  l: Locale;
  csrf: string;
  data: View;
  refreshLedger: () => void;
}) {
  const t = tr(l);
  if (data.Tenant !== "Mirae")
    return (
      <p>
        {t(
          "No Odoo connection for this tenant.",
          "이 테넌트에 연결된 Odoo가 없습니다.",
          "لا يوجد اتصال Odoo لهذا المستأجر.",
        )}
      </p>
    );
  return (
    <JoinedReceipts
      key={csrf + data.Month}
      filters={filters}
      refreshLedger={refreshLedger}
      t={t}
      data={data}
      csrf={csrf}
    />
  );
}

function JoinedReceipts({
  t,
  csrf,
  data,
  refreshLedger,
  filters,
}: {
  filters: ReceiptFilters;
  t: Translator;
  csrf: string;
  data: View;
  refreshLedger: () => void;
}) {
  const { book, asOf, error, reload } = useReceiptBook(csrf, true);
  const stale = !!book?.LedgerVersion && book.LedgerVersion !== data.Version;
  useEffect(() => {
    if (stale) refreshLedger();
  }, [stale, refreshLedger]);
  if (error || book?.Reviewer || (book && !book.LedgerVersion))
    return (
      <p role="alert">
        {t(
          "Odoo results unavailable. Check connection and access.",
          "Odoo 회신을 조회할 수 없습니다. 연결과 권한을 확인하세요.",
          "تعذّر تحميل نتائج Odoo. تحقق من الاتصال والصلاحيات.",
        )}{" "}
        <Button onClick={reload}>
          {t("Retry", "다시 시도", "إعادة المحاولة")}
        </Button>
      </p>
    );
  if (!book || stale)
    return (
      <p role="status">{t("Loading…", "불러오는 중…", "جارٍ التحميل…")}</p>
    );
  const source = new Map(
    (book.Results ?? [])
      .filter((r) => r.Month === data.Month)
      .map((r) => [r.Account, r]),
  );
  const rows = (data.InvoiceIndex ?? []).map((x) => {
    const r = source.get(x.Account);
    if (
      r &&
      r.Number === x.Number &&
      r.Contract === x.Contract &&
      r.Charge === x.Total
    )
      return r;
    return {
      Month: data.Month,
      Contract: x.Contract,
      Account: x.Account,
      Number: x.Number,
      Charge: x.Total,
      Entry: "",
      Status: r ? "reconcile" : "missing",
    };
  });
  return (
    <div className="recurring-body">
      <div className="recurring-row">
        <strong>
          {t(
            "Issued invoices and Odoo entries",
            "발행 청구서와 Odoo 전표",
            "الفواتير الصادرة وقيود Odoo",
          )}
        </strong>
        <AsOf t={t} value={asOf} />
      </div>
      <Receipts filters={filters} t={t} book={{ ...book, Results: rows }} />
    </div>
  );
}
