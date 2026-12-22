import {CasePanel} from "./CasePanel";
import { useEffect, useState } from "react";
import type { Session } from "../../../../service/api";
import type { Locale } from "../../../../shared/types";
import logo from "../../../../../../../packages/design-system/assets/logo/hb-lockup-reverse.svg";
import "./customer-invoices.css";

export const portalRoute = (hash: string) => /^#\/portal\/(overview|documents|cases)(?:\?|$)/.test(hash);

type Invoice = {
  Number: string; Issuer: string; Period: string; Issued: string; Currency: string; Tax: string; Total: string;
  Lines: { Service: string; Amount: string }[];
};
type Published = { case_documents?: Record<string,string>; case_document?: string; recorded_utc?: string; discount_line?: number; statement?: Invoice; recipient: string; invoices: Invoice[]; demo: boolean; expires_in: number };
type Read = "loading" | "denied" | "error" | "expired" | Published;

function formatMoney(text: string, currency: string, demo: boolean) {
  const [whole, decimals] = text.split(".");
  const fraction = demo && currency === "USD" ? (decimals ?? "").padEnd(2,"0") : decimals;
  return <bdi dir="ltr">{whole.replace(/\B(?=(\d{3})+(?!\d))/g, ",")}{fraction && "." + fraction} {currency}</bdi>;
}

export function CustomerInvoices({ locale, session, signOut }: { locale: Locale; session: Session; signOut: () => void }) {
  const t = (ko: string, en: string, ar: string) => locale === "ko" ? ko : locale === "ar" ? ar : en;
  const [turn, update] = useState(0);
  const [read, set] = useState<{ session: Session; turn: number; result: Read }>();
  const [selection, select] = useState("");
  const result = read?.session === session && read.turn === turn ? read.result : "loading";
  const data = typeof result === "object" ? result : null;
  const inquiries = location.hash.split("?")[0] === "#/portal/cases";
  const invoice = selection ? data?.invoices.find(v => v.Number === selection) : data?.invoices[0];
  const history = location.hash.split("?")[0] === "#/portal/documents";
  const pending = !history && !!data?.statement;
  const doc = pending ? data?.statement : invoice;
  const grant = (v: Invoice) => {
    if (!data) return;
    if (data.demo && data.case_document) {
      if (data.statement ? v === data.statement && !data.invoices.length : data.invoices.length === 1 && v === data.invoices[0]) return data.case_document;
      return;
    }
    if (v !== data.statement && v.Number && data.case_documents && Object.hasOwn(data.case_documents, v.Number)) return data.case_documents[v.Number];
  };
  const caseToken = doc && grant(doc);
  const available = data ? [...(data.statement ? [data.statement] : []), ...data.invoices].filter(v => !!grant(v)) : [];
  const selectedCase = selection && available.find(v => grant(v) === selection);
  const discount = data?.demo && data.discount_line !== undefined ? doc?.Lines[data.discount_line] : undefined;
  const changes = new Map([
    ["Monthly fixed fee", t("월 고정 요금","Monthly fixed fee","رسوم شهرية ثابتة")],
    ["One-time adjustment", t("일회성 조정","One-time adjustment","تسوية لمرة واحدة")],
    ["Additional discount", t("추가 할인","Additional discount","خصم إضافي")],
  ]);
  const change = (line: Invoice["Lines"][number]) => !!data?.demo && changes.has(line.Service);
  const services = doc?.Lines.filter(line => line !== discount && !change(line)) ?? [];
  const adjustments = doc?.Lines.filter(line => line !== discount && change(line)) ?? [];
  const money = (text: string, currency: string) => formatMoney(text, currency, !!data?.demo);
  const pretax = t("세전 청구액","Subtotal before tax","المجموع قبل الضريبة");
  const refresh = () => update(n => n + 1);
  useEffect(() => {
    const controller = new AbortController();
    let timer: number | undefined;
    const start = performance.now();
    const show = (value: Read) => {
      if (!controller.signal.aborted) set({ session, turn, result: value });
    };
    const leave = () => { show("expired"); controller.abort(); };
    const visibility = () => { if (document.hidden) leave(); else refresh(); };
    const restore = (event: PageTransitionEvent) => { if (event.persisted) refresh(); };
    window.addEventListener("pagehide", leave);
    window.addEventListener("pageshow", restore);
    document.addEventListener("visibilitychange", visibility);
    void (async () => {
      try {
        const res = await fetch("/api/v1/portal/invoices", {
          signal: controller.signal, cache: "no-store", credentials: "same-origin", redirect: "error",
          headers: { "X-HB-Client": "console", "X-CSRF-Token": session.csrf },
        });
        if (!res.ok) return show(res.status === 401 ? "expired" : [403,404].includes(res.status) ? "denied" : "error");
        const body: Published = await res.json();
        if (controller.signal.aborted) return;
        const ttl = Math.min(body.expires_in * 1000, 60000) - (performance.now() - start);
        if (!(ttl > 0)) return show("expired");
        show(body);
        timer = window.setTimeout(refresh, ttl);
      } catch { show("error"); }
    })();
    return () => {
      controller.abort();
      window.clearTimeout(timer);
      window.removeEventListener("pagehide", leave);
      window.removeEventListener("pageshow", restore);
      document.removeEventListener("visibilitychange", visibility);
    };
  }, [session, turn]);
  const title = t("내 청구서", "My invoices", "فواتيري");
  const cases = t("내 문의", "My inquiries", "استفساراتي");
  const all = t("발행 내역", "Invoice history", "سجل الفواتير");
  return (
    <div className="recipient" lang={locale} dir={locale === "ar" ? "rtl" : "ltr"}>
      <header>
        <img src={logo} alt="Hybrid Billing" />
        <select aria-label={t("언어","Language","اللغة")} value={locale} onChange={e => { location.hash = location.hash.split("?")[0] + "?lang=" + e.target.value; }}>
          <option value="ko">한국어</option><option value="en">English</option><option value="ar">العربية</option>
        </select>
        <button onClick={signOut}>{t("로그아웃","Sign out","تسجيل الخروج")}</button>
      </header>
      <main>
        <nav>
          <a aria-current={!history && !inquiries ? "page" : undefined} href={"#/portal/overview?lang="+locale}>{title}</a>
          <a aria-current={history ? "page" : undefined} href={"#/portal/documents?lang="+locale}>{all}</a>
          <a aria-current={inquiries ? "page" : undefined} href={"#/portal/cases?lang="+locale}>{cases}</a>
        </nav>
        <div className="recipient-title">
          <h1>{inquiries ? cases : history ? all : title}</h1>
          {data?.demo && <strong>{t("데모","Demo","عرض تجريبي")}</strong>}
          {data && <bdi>{data.recipient}</bdi>}
        </div>
        {!data ? <div role="status">
          <p>{result === "loading" ? t("청구서를 불러오는 중입니다.","Loading invoices…","جارٍ تحميل الفواتير…")
            : result === "denied" ? t("이 계정으로 볼 수 있는 청구 내역이 없습니다.","Billing history is unavailable for this account.","سجل الفواتير غير متاح لهذا الحساب.")
            : result === "expired" ? t("접근 권한을 다시 확인해 주세요.","Please check your access again.","يرجى التحقق من صلاحية الوصول مجددًا.")
            : t("청구서를 불러오지 못했습니다.","Could not load invoices.","تعذّر تحميل الفواتير.")}</p>
          {result !== "loading" && <button onClick={refresh}>{t("다시 확인","Try again","إعادة المحاولة")}</button>}
        </div> : inquiries ? <section className="recipient-inquiries">
          {!available.length ? <p role="status">{t("문의 가능한 문서가 없습니다. 명세서나 청구서가 공개되고 문의 권한이 있으면 여기서 선택할 수 있습니다.","You can select a shared statement or invoice here once you have permission to ask about it.","يمكنك اختيار كشف أو فاتورة مشتركة هنا عند توفر صلاحية الاستفسار عنها.")}</p> : <>
            <h2>{t("문의할 문서 선택","Select a document","اختر مستندًا")}</h2>
            <div className="recipient-list">
              {available.map(v => <button key={grant(v)} type="button" aria-pressed={selectedCase === v} onClick={() => select(grant(v)!)}>
                <bdi>{v.Period}</bdi> <bdi>{v === data.statement ? t("발행 전 명세","Statement","كشف أولي") : v.Number}</bdi>
                <strong>{money(v.Total,v.Currency)}</strong>
              </button>)}
            </div>
            {selectedCase && <CasePanel key={selection} session={session} locale={locale} token={selection} issued={selectedCase !== data.statement}/>}
          </>}
        </section> : !doc ? <section className="recipient-empty">
          <h2>{history ? t("발행 내역이 없습니다.","No invoice history","لا يوجد سجل فواتير") : t("아직 공개된 명세서가 없습니다.","No statement shared yet","لم تتم مشاركة كشف بعد")}</h2>
          <p>{history ? t("발행된 청구서를 월별로 확인할 수 있습니다.","Issued invoices will appear here by month.","ستظهر الفواتير الصادرة هنا حسب الشهر.") : t("명세가 공개되면 서비스별 요금과 할인을 확인할 수 있습니다.","See charges and discounts by service once a statement is shared.","ستظهر الرسوم والخصومات حسب الخدمة عند مشاركة الكشف.")}</p>
          {history && data.statement && <a href={"#/portal/overview?lang="+locale}>
            {t("발행 전 명세 보기","View current statement","عرض الكشف الأولي")} · <bdi>{data.statement.Period}</bdi>
          </a>}
        </section> :
          <div className="recipient-body" data-history={history}>
            {history && <section aria-label={all} className="recipient-list">
              {data.invoices.map(v => <button type="button" key={v.Number} aria-pressed={v === doc} onClick={() => {
                select(v.Number);
                document.getElementById("customer-invoice")?.focus();
              }}>
                <bdi dir="ltr">{v.Period}</bdi><strong>{money(v.Total,v.Currency)}</strong>
                <bdi>{v.Number}</bdi><bdi dir="ltr">{v.Issued}</bdi>
              </button>)}
            </section>}
            <article id="customer-invoice" tabIndex={-1}>
              <div className="recipient-rail">
              <span className="recipient-stage">{pending ? t("발행 전","Not issued","قبل الإصدار") : t("발행 완료","Issued","صدرت")}</span>
              <div className="recipient-summary">
                <div>
                  <span>{t("청구 월","Billing month","شهر الفاتورة")}</span>
                  <h2><bdi dir="ltr">{doc.Period}</bdi></h2>
                </div>
                <div>
                  <span>{pending ? pretax : t("최종 청구액","Invoice total","إجمالي الفاتورة")}</span>
                  <strong>{money(doc.Total, doc.Currency)}</strong>
                </div>
              </div>
              {pending ? <p className="recipient-pending">{t("발행 전 명세입니다. 세금과 최종 납부액은 발행 후 확인할 수 있습니다.", "Statement only. Tax and the final amount will appear when the invoice is issued.", "هذا كشف أولي. تظهر الضريبة والمبلغ النهائي عند إصدار الفاتورة.")}</p> : <dl>
                <div><dt>{t("발행사","Issuer","جهة الإصدار")}</dt><dd><bdi>{doc.Issuer}</bdi></dd></div>
                <div><dt>{t("청구서 번호","Invoice number","رقم الفاتورة")}</dt><dd><bdi>{doc.Number}</bdi></dd></div>
                <div><dt>{data.demo && data.discount_line !== undefined && !data.recorded_utc ? t("발행 기록일 (UTC)","Issue recorded (UTC)","تاريخ تسجيل الإصدار (UTC)") : t("최종 발행일","Issue date","تاريخ الإصدار")}</dt><dd><bdi dir="ltr">{doc.Issued}</bdi></dd></div>
                {data.recorded_utc && <div><dt>{t("발행 기록일 (UTC)","Issue recorded (UTC)","تاريخ تسجيل الإصدار (UTC)")}</dt><dd><bdi dir="ltr">{data.recorded_utc}</bdi></dd></div>}
              </dl>}
              {!history && <a href={"#/portal/documents?lang="+locale}>{t("전체 발행 내역 보기","View all invoices","عرض كل الفواتير")}</a>}
              </div>
              <table>
                <thead><tr><th scope="col">{t("상품 및 서비스","Products and services","المنتجات والخدمات")}</th><th scope="col">{t("금액","Amount","المبلغ")}</th></tr></thead>
                <tbody>
                  {services.map((line,i) => (
                    <tr key={i}><th scope="row"><bdi>{line.Service}</bdi></th><td>{money(line.Amount,doc.Currency)}</td></tr>
                  ))}
                </tbody>
                {(adjustments.length>0 || discount) && <tbody>
                  <tr className="recipient-group"><th scope="rowgroup" colSpan={2}>
                    {t("요금 조정 및 할인","Fees, adjustments and discounts","الرسوم والتسويات والخصومات")}
                  </th></tr>
                  {adjustments.map((line,i) => <tr key={i}>
                    <th scope="row">{changes.get(line.Service)}</th>
                    <td>{money(line.Amount,doc.Currency)}</td>
                  </tr>)}
                  {discount && <tr className="recipient-saving">
                    <th scope="row">{t("계약 할인 · ","Contract discount · ","خصم العقد · ")}<bdi dir="ltr">{discount.Service}</bdi></th>
                    <td>{money(discount.Amount,doc.Currency)}</td>
                  </tr>}
                </tbody>}
                <tfoot>
                  {!pending && <tr><th scope="row">{t("세금","Tax","الضريبة")}</th><td>{money(doc.Tax,doc.Currency)}</td></tr>}
                  <tr><th scope="row">{pending ? pretax : t("총 청구액","Total","الإجمالي")}</th><td>{money(doc.Total,doc.Currency)}</td></tr>
                </tfoot>
              </table>

              {caseToken && <CasePanel key={caseToken} session={session} locale={locale} token={caseToken} issued={!pending}/>}
            </article>
          </div>}
      </main>
    </div>
  );
}
