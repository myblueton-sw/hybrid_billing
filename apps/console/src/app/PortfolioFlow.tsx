import { useState, type ReactNode } from "react";
import { Button } from "../shared/controls/Button";
import { format, portfolioHeaders, type Panel, type TrainingInvoice } from "./portfolio-model";

export type FlowProps = Panel & { csrf: string; reload: () => void };
export function Command({
  p,
  action,
  label,
  children,
  fields = {},
  disabled,
  onComplete,
}: {
  p: FlowProps;
  action: string;
  label: string;
  children?: ReactNode;
  fields?: Record<string, string | number | import("./PortfolioInternal").SavedScope>;
  disabled?: boolean;
  onComplete?: () => void;
}) {
  const { data: d, t } = p;
  const [busy, setBusy] = useState(false);
  const [failed, fail] = useState(false);
  async function run() {
    if (busy || disabled || !d.Version) return;
    setBusy(true);
    fail(false);
    try {
      const result = await fetch("/api/v1/demo/portfolio", {
        method: "POST",
        headers: portfolioHeaders(p.csrf),
        redirect: "error",
        body: JSON.stringify({
          Action: action,
          Version: d.Version,
          Month: d.Month,
          ...fields,
        }),
      });
      if (!result.ok) throw Error();
      if (onComplete) onComplete();
      else p.reload();
    } catch {
      fail(true);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <Button
        type="button"
        size="compact"
        variant={action === "switch" ? "secondary" : "primary"}
        data-action={action}
        busy={busy}
        blocked={disabled || !d.Version || failed}
        onClick={(ev) => {
          if (!children) {
            void run();
            return;
          }
          const dialog = ev.currentTarget
            .nextElementSibling as HTMLDialogElement;
          dialog.showModal();
        }}
      >
        {label}
      </Button>
      {children && (
        <dialog
          className="pf-dialog"
          aria-label={label}
          onCancel={(ev) => {
            if (busy) ev.preventDefault();
          }}
        >
          <form method="dialog">
            <strong>{label}</strong>
            {children}
            {failed ? (
              <p role="alert">
                {t(
                  "Refresh to check the latest state.",
                  "새로 고침으로 현재 상태를 확인하세요.",
                  "حدّث الصفحة للتحقق من الحالة.",
                )}
              </p>
            ) : null}
            <div className="pf-tools">
              <Button size="compact" type="submit" blocked={busy}>
                {t("Cancel", "취소", "إلغاء")}
              </Button>
              <Button
                type="button"
                data-confirm={action}
                variant="primary"
                size="compact"
                busy={busy}
                blocked={failed}
                onClick={() => void run()}
              >
                {label}
              </Button>
            </div>
          </form>
        </dialog>
      )}
      {failed && !children && (
        <p role="alert">
          {t(
            "Refresh to check the latest state.",
            "새로 고침으로 현재 상태를 확인하세요.",
            "حدّث الصفحة للتحقق من الحالة.",
          )}
        </p>
      )}
    </>
  );
}

export function CloseMonth(p: FlowProps) {
  const { data: d, t, href, names } = p;
  const closed = d.Phase === "settled",
    issued = d.Phase === "issued";
  const lock = closed && !!d.SourceAccounts && !d.Locked;
  const action = lock ? "close" : closed ? "split" : "settle";
  const label = lock ? t("Close month", "월 마감", "إقفال الشهر") : closed && d.SourceAccounts
    ? t("Issue invoices", "청구서 발행", "إصدار الفواتير") : closed
    ? t("Issue by account", "계정별 발행", "إصدار حسب الحساب")
    : t("Confirm settlement", "월 정산 확정", "تأكيد التسوية");
  const count = d.WholeCustomers;

  const status = d.Published
    ? t("Published", "포털 공개 완료", "تم النشر")
    : d.SourceAccounts && issued ? names.issued : d.Final || d.Locked
      ? t("Month closed", "월 마감 완료", "تم إقفال الشهر")
      : names[d.Phase];

  return (
    <details className="pf-month-actions">
      <summary>
        <span>{t("Whole-month actions", "월 전체 처리", "إجراءات الشهر بالكامل")} · <bdi>{d.Month}</bdi></span>
        <span className="pf-state">{status}</span>
        <span>{t("All customers", "전체 고객", "جميع العملاء")} {count.toLocaleString()}</span>
      </summary>
      <section className="pf-month-bar">
        <div>
          <div className="pf-month-main">
            <strong>
              {d.Month} · {t("Whole month", "월 전체", "الشهر الكامل")}
            </strong>
            <span className="pf-state">{status}</span>
            <bdi dir="ltr">{format(d.Whole.Charge)} USD</bdi>
          </div>
          <small>
            {count.toLocaleString()} {t("customers", "고객사", "عميل")} ·{" "}
            {d.WholeAccounts.toLocaleString()} {d.SourceAccounts ? t("allocations","배분 항목","توزيعات") : t("accounts", "계정", "حساب")}
            {issued && (
              <>
                {" "}
                · {d.InvoiceCount.toLocaleString()}{" "}
                {t("invoices", "건 발행", "فاتورة")}
              </>
            )}
            {!!d.Adjustments && (
              <>
                {" "}
                · {t("Originally issued", "최초 발행액", "المبلغ الأصلي")}{" "}
                <bdi dir="ltr">
                  {format(d.Whole.Charge - d.Adjustments)} USD
                </bdi>
              </>
            )}
          </small>
          {d.SourceAccounts && (
            <small>
              {t("Source cost", "수집 원가","تكلفة المصدر")} <bdi dir="ltr">{format(d.Whole.Cost)} USD</bdi> · {t("Markup","계약 가산액","الزيادة")} <bdi dir="ltr">{format(d.Whole.Charge-d.Adjustments-d.Whole.Cost)} USD</bdi>
            </small>
          )}
          {!issued && (
            <small>
              {t(
                "Settlement and issue apply to every customer, regardless of list filters.",
                "정산과 발행은 조회 필터와 관계없이 전체 고객에게 적용됩니다.",
                "تنطبق التسوية والإصدار على كل العملاء بغض النظر عن الفلاتر.",
              )}
            </small>
          )}
          {d.Published && (
            <small>
              Arbor Bay Retail · {d.PortalCount}{" "}
              {t("published", "건 공개", "منشورة")} ·{" "}
              {t(
                "Use a separate customer session",
                "별도 브라우저에서 고객으로 로그인",
                "ادخل بجلسة عميل منفصلة",
              )}
            </small>
          )}
        </div>
        <div className="pf-tools">
          {issued && d.Split && (
            <>
              {!d.Final ? (
                <Command
                  p={p}
                  action="close"
                  label={t("Close month", "월 마감", "إقفال الشهر")}
                >
                  <p>
                    {d.Month} ·{" "}
                    {t(
                      "Verify every invoice against the settlement and lock the month.",
                      "발행 내역과 정산액을 대조한 뒤 마감합니다. 이후 변경은 정정으로만 가능합니다.",
                      "مطابقة الفواتير مع التسوية وإقفال الشهر.",
                    )}
                  </p>
                  <strong>{format(d.Whole.Charge)} USD</strong>
                </Command>
              ) : (
                d.Training &&
                d.PortalCount > 0 &&
                (!d.Published ? (
                  <Command
                    p={p}
                    action="publish"
                    label={t(
                      "Publish to portal",
                      "고객 포털 공개",
                      "نشر في البوابة",
                    )}
                  >
                    <p>Arbor Bay Retail · C0001 · {d.Month}</p>
                    <strong>
                      {d.PortalCount}{" "}
                      {t(
                        "invoices · Demo customer only",
                        "건 · 이 데모 고객에게만 공개합니다.",
                        "فواتير لهذا العميل التجريبي فقط",
                      )}
                    </strong>
                  </Command>
                ) : null)
              )}
              {d.Published && (
                <a
                  href={
                    "/?service=api&lang=" +
                    (p.params.get("lang") ?? "ko") +
                    "#/portal/documents"
                  }
                >
                  {t("Customer portal", "고객 포털", "بوابة العميل")}
                </a>
              )}
            </>
          )}
          {issued ? (
            <a
              href={href("I01", {
                ...(d.SourceAccounts ? {} : {customer: "", provider: "", business: "", account: ""}),
                area: "",
              })}
            >
              {t("View invoices", "발행 내역 보기", "عرض الفواتير")} ›
            </a>
          ) : (
            <>
              <Command p={p} action={action} label={label}>
                <span>
                  {d.Tenant} · {d.Month} · {t("All customers", "전체 고객", "جميع العملاء")} {count.toLocaleString()}
                </span>
                <strong dir="ltr">{format(d.Whole.Charge)} USD</strong>
                {!closed && (
                  <small>
                    {t(
                      "Checks account mappings, contracts and cost totals.",
                      "계정 매핑과 계약, 배분 전후의 원가 합계를 확인합니다.",
                      "يتحقق من الحسابات والعقود وإجمالي التكلفة.",
                    )}
                  </small>
                )}
                <p>
                  {lock
                    ? t("Reconcile and lock the settlement before issuing invoices.", "수집 원가와 배분 합계를 대조하고 월 정산을 마감합니다. 마감 후 청구서를 발행할 수 있습니다.", "مطابقة تكاليف المصدر والتوزيع وإقفال الشهر قبل إصدار الفواتير.")
                    : closed && d.SourceAccounts
                    ? t("Issue one demo invoice per allocation. No delivery or payment.", "배분 항목마다 데모 청구서를 한 장씩 발행합니다. 발송과 결제는 진행하지 않습니다.", "إصدار فاتورة تجريبية لكل بند توزيع دون إرسال أو دفع.")
                    : closed
                    ? t(
                        "Issue one invoice per contract and account. No delivery or payment.",
                        "같은 계약도 계정별로 청구서를 한 장씩 발행합니다. 발송과 결제는 진행하지 않습니다.",
                        "إصدار فاتورة تجريبية لكل عقد وحساب دون إرسال أو دفع.",
                      )
                    : t(
                        "Closing locks all customer allocations for this month.",
                        "정산을 확정하면 이번 달 모든 고객의 배분을 변경할 수 없습니다.",
                        "يقفل هذا الإجراء توزيع التكلفة لكل العملاء لهذا الشهر.",
                      )}
                </p>
              </Command>
            </>
          )}
        </div>
      </section>
    </details>
  );
}

export function InvoiceTarget({ p, invoice }: { p: FlowProps; invoice?: TrainingInvoice }) {
  const { data: d, t } = p;
  return <div className="pf-rate-context">
    <strong><bdi>{d.Detail?.Name}</bdi> · <bdi>{d.Detail?.ID}</bdi></strong>
    <span><bdi>{d.Month}</bdi> · <bdi>{invoice?.Number ?? d.Detail?.Document}</bdi></span>
    {invoice && <>
      <span>{t("Contract", "계약", "العقد")} <bdi>{invoice.Contract}</bdi> · <bdi>{invoice.Service}</bdi></span>
      <span>{d.SourceAccounts ? t("Allocation ID", "배분 ID", "معرّف التوزيع") : t("Account", "계정", "الحساب")} <bdi>{invoice.Account}</bdi></span>
    </>}
  </div>;
}

export function InvoiceQuestion(p: FlowProps & { invoice?: TrainingInvoice }) {
  const { t, data: d } = p;
  const [topic, choose] = useState("amount");
  if (!d.CanInquire || !d.Detail?.Document || (d.Split && !p.invoice)) return null;
  const topics: Record<string, string> = {
    amount: t("Amount", "청구 금액", "المبلغ"),
    quantity: t("Usage", "사용량", "الاستهلاك"),
    rate: t("Rate", "요율", "التعرفة"),
  };
  return (
    <div className="pf-tools">
      <label>
        {t("Inquiry topic", "문의 항목", "موضوع الاستفسار")}
        <select value={topic} onChange={(e) => choose(e.target.value)}>
          {Object.entries(topics).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
        </select>
      </label>
      <Command
        p={p}
        action="inquire"
        label={t("Simulate inquiry", "데모 문의 접수", "محاكاة استفسار")}
        fields={{ Customer: d.Detail.ID, Topic: topic, Number: p.invoice?.Number ?? d.Detail.Document }}
        onComplete={() => {
          location.hash =
            "#/credits-cases?practice=1&portfolio=msp&returnMonth=" +
            d.Month +
            "&lang=" +
            (p.params.get("lang") === "en"
              ? "en"
              : p.params.get("lang") === "ar"
                ? "ar"
                : "ko");
        }}
      >
        <InvoiceTarget p={p} invoice={p.invoice} />
        <span>{t("Inquiry topic", "문의 항목", "موضوع الاستفسار")} · {topics[topic]}</span>
      </Command>
    </div>
  );
}
