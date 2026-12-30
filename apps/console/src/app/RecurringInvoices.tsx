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
} from "./portfolio-model";
import "./recurring-invoices.css";

type Rule = {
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
  Version: string;
  Periods: string[];
  Pending: Rule | null;
  Reviewer: boolean;
  Rules: Record<string, Rule> | null;
  Customers: Record<string, string>;
  Results: Result[] | null;
  Locked: string[] | null;
};
type Props = { l: Locale; csrf: string; reload?: () => void };
const path = "/api/v1/demo/portfolio";
const pad = (n: number) => String(n).padStart(2, "0");
const time = (r: Rule) => pad(r.Hour) + ":" + pad(r.Minute);
const clean = (r: Rule): Rule => ({
  Contract: r.Contract,
  Mode: r.Mode,
  First: r.Mode === "monthly" ? r.First : "",
  Last: r.Mode === "monthly" ? r.Last : "",
  Day: r.Mode === "monthly" ? r.Day : 0,
  Hour: r.Mode === "monthly" ? r.Hour : 0,
  Minute: r.Mode === "monthly" ? r.Minute : 0,
});
const summary = (t: Translator, r?: Rule) =>
  !r ? (
    t("Off", "사용 안 함", "متوقف")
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

export function RecurringInvoices({ l, csrf, reload }: Props) {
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
        if (!c.signal.aborted) enable(r.ok);
      })
      .catch(() => {});
    return () => c.abort();
  }, [csrf]);
  if (!available) return null;
  const title = t("Recurring invoices", "계약별 자동 발행", "الفوترة الدورية");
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
  close,
}: Props & { title: string; close: () => void }) {
  const t = tr(l);
  const [book, set] = useState<Book>();
  const [busy, wait] = useState(false);
  const [failed, fail] = useState(false);
  const [results, show] = useState(false);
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
      className="recurring-dialog"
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
              <div className="recurring-row">
                <Button
                  aria-pressed={!results}
                  variant={!results ? "primary" : "secondary"}
                  onClick={() => show(false)}
                >
                  {t("Schedules", "발행 일정", "الجداول")}
                </Button>
                <Button
                  aria-pressed={results}
                  data-recurring="results"
                  variant={results ? "primary" : "secondary"}
                  onClick={() => show(true)}
                >
                  {t("Odoo results", "Odoo 처리 결과", "نتائج Odoo")} ·{" "}
                  {book.Results?.length ?? 0}
                </Button>
              </div>
            )}
            {results ? (
              <Receipts t={t} book={book} />
            ) : (
              <>
                <section className="recurring-block">
                  <strong>
                    {t("Default schedule", "기본 일정", "الجدول الافتراضي")} ·{" "}
                    <span>{summary(t, rules["*"])}</span>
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
                {p ? (
                  <section className="recurring-block" data-recurring="pending">
                    <h3>
                      {t("Pending approval", "승인 대기", "بانتظار الاعتماد")}
                    </h3>
                    <strong>
                      <bdi>{p.Contract === "*" ? all : p.Contract}</bdi> ·{" "}
                      <span>{summary(t, p)}</span>
                    </strong>
                    {book.Reviewer ? (
                      <div className="recurring-row">
                        <Button
                          variant="primary"
                          blocked={busy || failed}
                          data-recurring="approve"
                          onClick={() => request("approve", p)}
                        >
                          {t("Approve schedule", "일정 승인", "اعتماد الجدول")}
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
                          "A second administrator must approve in Connections.",
                          "연결 메뉴에서 다른 관리자의 승인이 필요합니다.",
                          "يلزم اعتماد مسؤول آخر من صفحة الاتصالات.",
                        )}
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
                <p>
                  {t(
                    "Only unissued accounts in closed months are eligible. Overdue invoices run after approval. Finance posts each draft in Odoo.",
                    "마감한 달의 미발행 계정만 대상입니다. 발행일이 지났으면 승인 후 발행합니다. 전표는 Odoo에서 재무 담당자가 확정합니다.",
                    "للحسابات غير المفوترة في الأشهر المقفلة فقط. تصدر الفواتير المتأخرة بعد الاعتماد ويرحّل المسؤول المالي المسودات في Odoo.",
                  )}
                </p>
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

function Receipts({ book, t }: { book: Book; t: Translator }) {
  const [q, find] = useState("");
  const [status, pick] = useState("");
  const [page, go] = useState(0);
  const labels: Record<string, string> = {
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
  const start =
    Math.min(page, Math.max(0, Math.ceil(rows.length / 10) - 1)) * 10;
  return (
    <>
      <div className="recurring-fields">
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
              find(e.target.value);
              go(0);
            }}
          />
        </label>
        <label>
          {t("Odoo status", "Odoo 상태", "حالة Odoo")}
          <select
            name="status"
            value={status}
            onChange={(e) => {
              pick(e.target.value);
              go(0);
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
      </div>
      <strong role="status">
        {rows.length.toLocaleString()} ·{" "}
        <bdi>{format(rows.reduce((v, r) => v + r.Charge, 0))} USD</bdi>
      </strong>
      {!!rows.length && (
        <div className="recurring-result recurring-head">
          <strong>
            {t("Customer · Account", "고객 · 계정", "العميل والحساب")}
          </strong>
          <strong>{t("Invoice", "청구서", "الفاتورة")}</strong>
          <strong>{t("Odoo entry", "Odoo 전표", "قيد Odoo")}</strong>
          <strong>{t("Amount", "청구액", "المبلغ")}</strong>
        </div>
      )}
      {rows.slice(start, start + 10).map((r) => (
        <article
          key={r.Number}
          className="recurring-result"
          data-state={r.Status}
        >
          <div>
            <strong>{book.Customers[r.Contract.split("-")[0]]}</strong>
            <bdi>
              {r.Contract} · {r.Account}
            </bdi>
          </div>
          <div>
            <bdi>{r.Month}</bdi>
            <bdi dir="ltr">{r.Number}</bdi>
          </div>
          <div>
            <strong>{labels[r.Status]}</strong>
            <bdi dir="ltr">{r.Entry || "—"}</bdi>
          </div>
          <strong>
            <bdi>{format(r.Charge)} USD</bdi>
          </strong>
        </article>
      ))}
      {rows.length > 10 && (
        <div className="recurring-row">
          <Button blocked={!start} onClick={() => go(start / 10 - 1)}>
            {t("Previous", "이전", "السابق")}
          </Button>
          {start / 10 + 1} / {Math.ceil(rows.length / 10)}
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
