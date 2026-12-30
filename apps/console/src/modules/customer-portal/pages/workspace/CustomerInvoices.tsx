import { matchesInvoice } from "./invoice-search";
import {CustomerAllocation, type CustomerAllocationData} from "./CustomerAllocation";
import { FileIcon } from "../../../../shared/controls/FilePicker";
import {CasePanel} from "./CasePanel";
import { useEffect, useRef, useState } from "react";
import type { Session } from "../../../../service/api";
import type { Locale } from "../../../../shared/types";
import logo from "../../../../../../../packages/design-system/assets/logo/hb-lockup-reverse.svg";
import "./customer-invoices.css";

export const portalRoute = (hash: string) => /^#\/portal\/(overview|documents|cases)(?:\?|$)/.test(hash);

type Invoice = {
  Number: string; Issuer: string; Period: string; Issued: string; Currency: string; Tax: string; Total: string;
  Lines: { Service: string; Amount: string }[];
};
type Published = { allocations?: Record<string, CustomerAllocationData>; csv_documents?: Record<string,string>; replacements?: Record<string,string>; case_documents?: Record<string,string>; case_document?: string; recorded_utc?: string; discount_line?: number; statement?: Invoice; recipient: string; invoices: Invoice[]; demo: boolean; expires_in: number };
type Read = "loading" | "denied" | "error" | "expired" | Published;

function formatMoney(text: string, currency: string) {
  const [whole, decimals] = text.split(".");
  const fraction = currency === "USD" ? (decimals ?? "").padEnd(2,"0") : decimals;
  return <bdi dir="ltr">{whole.replace(/\B(?=(\d{3})+(?!\d))/g, ",")}{fraction && "." + fraction} <span className="money-unit">{currency}</span></bdi>;
}

export function CustomerInvoices({ locale, session, signOut }: { locale: Locale; session: Session; signOut: () => void }) {
  const t = (ko: string, en: string, ar: string) => locale === "ko" ? ko : locale === "ar" ? ar : en;
  const [turn, update] = useState(0);
  const [read, set] = useState<{ session: Session; turn: number; result: Read }>();
  const [selection, select] = useState("");
  const result = read?.session === session && read.turn === turn ? read.result : "loading";
  const data = typeof result === "object" ? result : null;
  const inquiries = location.hash.split("?")[0] === "#/portal/cases";
  const ids = new URLSearchParams(location.hash.slice(location.hash.indexOf("?") + 1)).getAll("invoice");
  const requested = ids.length > 1 ? "" : ids[0];
  const [number, choose] = useState<string | undefined>(requested);
  const [showList, toggleList] = useState(false);
  const successors = new Map(Object.entries(data?.replacements ?? {}));
  const predecessors = new Map([...successors].map(([old, replacement]) => [replacement, old]));

  const version = (v: Invoice) => v === data?.statement ? "" : successors.has(v.Number)
    ? t("대체됨","Superseded","تم استبدالها")
    : predecessors.has(v.Number) ? t("재발행","Reissued","أعيد إصدارها") : "";
  const history = location.hash.split("?")[0] === "#/portal/documents";
  const currentInvoices = data?.invoices.filter(v=>!successors.has(v.Number)) ?? [];
  const shownInvoices = history ? data?.invoices ?? [] : currentInvoices;
  const searchInput = useRef<HTMLInputElement>(null);
  const [search, setSearch] = useState<{session: Session; text: string}>();
  const query = search?.session === session && shownInvoices.length > 1 ? search.text : "";
  const matches = shownInvoices.filter(v => matchesInvoice(v, query));
  const invoice = number === undefined ? currentInvoices[0] : shownInvoices.find(v => v.Number === number)
    ?? shownInvoices.find(v => v.Number === successors.get(number));
  const multiple = !data?.statement && shownInvoices.length > 1;
  const pending = !history && !!data?.statement && number === undefined;
  const doc = pending ? data?.statement : invoice;
  const unavailable = !!data && !inquiries && !doc && number !== undefined;
  const missingTitle = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (unavailable) missingTitle.current?.focus();
  }, [unavailable]);
  const filteredOut = !!doc && !!query && !matches.includes(doc);
  const grant = (v: Invoice) => {
    if (!data) return;
    if (data.demo && data.case_document) {
      if (data.statement ? v === data.statement && !data.invoices.length : data.invoices.length === 1 && v === data.invoices[0]) return data.case_document;
      return;
    }
    if (v !== data.statement && v.Number && data.case_documents && Object.hasOwn(data.case_documents, v.Number)) return data.case_documents[v.Number];
  };
  const current = pending ? undefined : doc?.Number;
  const target = current ?? number;
  const suffix = target === undefined ? "" : "&invoice=" + encodeURIComponent(target);
  const csvKey = current && data?.csv_documents && Object.hasOwn(data.csv_documents, current) ? data.csv_documents[current] : undefined;
  const evidence = current && data?.allocations?.[current];
  const next = current && successors.get(current);
  const previous = current && predecessors.get(current);
  const goTo = (id: string) => {
    choose(id);
    toggleList(false);
    document.getElementById("customer-invoice")?.focus();
  };
  const caseToken = doc && grant(doc);
  const available = data ? [...(data.statement ? [data.statement] : []), ...data.invoices].filter(v => !!grant(v)) : [];
  const selectedCase = available.find(v => grant(v) === selection) ?? available.find(v => v.Number === requested) ?? available[0];
  const selectedToken = selectedCase && grant(selectedCase);
  const former = selectedCase && predecessors.get(selectedCase.Number);
  const originalCase = former && data?.invoices.find(v => v.Number === former);
  const discount = data?.demo && data.discount_line !== undefined ? doc?.Lines[data.discount_line] : undefined;
  const changes = new Map([
    ["Monthly fixed fee", t("월 고정 요금","Monthly fixed fee","رسوم شهرية ثابتة")],
    ["One-time adjustment", t("일회성 조정","One-time adjustment","تسوية لمرة واحدة")],
    ["Additional discount", t("추가 할인","Additional discount","خصم إضافي")],
  ]);
  const change = (line: Invoice["Lines"][number]) => !!data?.demo && changes.has(line.Service);
  const services = doc?.Lines.filter(line => line !== discount && !change(line)) ?? [];
  const adjustments = doc?.Lines.filter(line => line !== discount && change(line)) ?? [];
  const money = (text: string, currency: string) => formatMoney(text, currency);
  const pretax = t("세전 청구액","Subtotal before tax","المجموع قبل الضريبة");
  const reconcileCompletion = (id: string, token: string) => {
    if (data?.invoices.some(v => v.Number === id)) return;
    if (inquiries) select(token);
    refresh();
  };
  const openReissued = (id: string) => {
    choose(id);
    location.hash = "/portal/documents?lang=" + locale + "&invoice=" + encodeURIComponent(id);
    refresh();
    window.scrollTo(0, 0);
  };
  const [accessChanged, notify] = useState(false);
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
        <select aria-label={t("언어","Language","اللغة")} value={locale} onChange={e => { location.hash = location.hash.split("?")[0] + "?lang=" + e.target.value + suffix; }}>
          <option value="ko">한국어</option><option value="en">English</option><option value="ar">العربية</option>
        </select>
        <button onClick={signOut}>{t("로그아웃","Sign out","تسجيل الخروج")}</button>
      </header>
      <main>
        <nav>
          <a aria-current={!history && !inquiries ? "page" : undefined} href={"#/portal/overview?lang="+locale+(data?.statement ? "" : suffix)}>{title}</a>
          <a aria-current={history ? "page" : undefined} href={"#/portal/documents?lang="+locale+suffix}>{all}</a>
          <a aria-current={inquiries ? "page" : undefined} href={"#/portal/cases?lang="+locale+(current ? "&invoice="+encodeURIComponent(current) : "")}>{cases}</a>
        </nav>
        <div className="recipient-title">
          <h1>{inquiries ? cases : history ? all : title}</h1>
          {data?.demo && <strong>{t("데모","Demo","عرض تجريبي")}</strong>}
          {data && <bdi>{data.recipient}</bdi>}
        </div>
        {accessChanged && data && <p role="status">{t("다운로드 권한이나 문서가 변경되어 목록을 갱신했습니다.","The document or download access changed. The list has been refreshed.","تغيّر المستند أو إذن التنزيل. تم تحديث القائمة.")}</p>}
        {!data ? <div role="status">
          <p>{result === "loading" ? t("청구서를 불러오는 중입니다.","Loading invoices…","جارٍ تحميل الفواتير…")
            : result === "denied" ? t("이 계정으로 볼 수 있는 청구 내역이 없습니다.","Billing history is unavailable for this account.","سجل الفواتير غير متاح لهذا الحساب.")
            : result === "expired" ? t("접근 권한을 다시 확인해 주세요.","Please check your access again.","يرجى التحقق من صلاحية الوصول مجددًا.")
            : t("청구서를 불러오지 못했습니다.","Could not load invoices.","تعذّر تحميل الفواتير.")}</p>
          {result !== "loading" && <button onClick={refresh}>{t("다시 확인","Try again","إعادة المحاولة")}</button>}
        </div> : inquiries ? <section className="recipient-inquiries">
          {!available.length ? <p role="status">{t("문의 가능한 문서가 없습니다. 명세서나 청구서가 공개되고 문의 권한이 있으면 여기서 선택할 수 있습니다.","You can select a shared statement or invoice here once you have permission to ask about it.","يمكنك اختيار كشف أو فاتورة مشتركة هنا عند توفر صلاحية الاستفسار عنها.")}</p> : <>
            {available.length === 1 && selectedCase ? <div className="recipient-document">
              <bdi dir="ltr">{selectedCase.Period}</bdi>
              <span className="recipient-stage">{selectedCase === data.statement ? t("발행 전 명세","Statement","كشف أولي") : <bdi>{selectedCase.Number}</bdi>}</span>
              <strong>{money(selectedCase.Total,selectedCase.Currency)}</strong>
            </div> : <>
            <h2 id="inquiry-documents">{t("청구 문서","Billing documents","مستندات الفوترة")}</h2>
            <select className="recipient-case-picker" aria-labelledby="inquiry-documents" value={selectedToken} onChange={e=>select(e.target.value)}>
              {available.map(v=><option key={grant(v)} value={grant(v)}>{v.Period} · {v.Number} · {v.Total} {v.Currency} {version(v)}</option>)}
            </select>
            <div className="recipient-list">
              {available.map(v => <button key={grant(v)} type="button" aria-pressed={selectedCase === v} onClick={() => select(grant(v)!)}>
                <bdi>{v.Period}</bdi> <bdi>{v === data.statement ? t("발행 전 명세","Statement","كشف أولي") : v.Number}</bdi>
                {version(v) && <span className="recipient-stage">{version(v)}</span>}
                <strong>{money(v.Total,v.Currency)}</strong>
                {data.allocations?.[v.Number] && <bdi className="recipient-service">{v.Lines[0].Service}</bdi>}
              </button>)}
            </div>
            </>}
            <div className="recipient-case-content">
            {selectedCase && available.length>1 && <div className="recipient-case-context">
              <strong><bdi>{selectedCase.Number}</bdi> · {money(selectedCase.Total,selectedCase.Currency)}</strong>
              {originalCase && grant(originalCase) && <button type="button" onClick={()=>select(grant(originalCase)!)}>{t("원본 문의 내역","Original requests","طلبات الفاتورة الأصلية")} · <bdi>{former}</bdi></button>}
            </div>}
            {selectedCase && selectedToken && <CasePanel onCompleted={reconcileCompletion} onReissued={openReissued} key={selectedToken} session={session} locale={locale} token={selectedToken} issued={selectedCase !== data.statement} archived={successors.has(selectedCase.Number)} replacement={!!data.allocations && predecessors.has(selectedCase.Number)}/>}
            </div>
          </>}
        </section> : unavailable ? <section className="recipient-unavailable" role="alert">
          <a href={"#/portal/documents?lang="+locale}>{t("발행 내역으로 돌아가기","Back to invoice history","العودة إلى سجل الفواتير")}</a>
          <h2 tabIndex={-1} ref={missingTitle}>{t("청구서를 볼 수 없습니다","Invoice not available","الفاتورة غير متاحة")}</h2>
          <p>{t("발행 내역에서 청구서 번호를 확인하세요.","Check the invoice number in your invoice history.","تحقق من رقم الفاتورة في سجل الفواتير.")}</p>
        </section> : !doc ? <section className="recipient-empty">
          <h2>{history ? t("발행 내역이 없습니다.","No invoice history","لا يوجد سجل فواتير") : t("아직 공개된 명세서가 없습니다.","No statement shared yet","لم تتم مشاركة كشف بعد")}</h2>
          <p>{history ? t("발행된 청구서를 월별로 확인할 수 있습니다.","Issued invoices will appear here by month.","ستظهر الفواتير الصادرة هنا حسب الشهر.") : t("명세가 공개되면 서비스별 요금과 할인을 확인할 수 있습니다.","See charges and discounts by service once a statement is shared.","ستظهر الرسوم والخصومات حسب الخدمة عند مشاركة الكشف.")}</p>
          {history && data.statement && <a href={"#/portal/overview?lang="+locale}>
            {t("발행 전 명세 보기","View current statement","عرض الكشف الأولي")} · <bdi>{data.statement.Period}</bdi>
          </a>}
        </section> :
          <div className="recipient-body" data-history={multiple || (history && data.invoices.length > 1)}>
            {(multiple || (history && data.invoices.length > 1)) && <section aria-label={all} className="recipient-list">
              <button className="recipient-picker" type="button" aria-expanded={showList} aria-controls="invoice-options" onClick={()=>toggleList(!showList)}>
                <span>{t("청구서 선택","Choose invoice","اختيار فاتورة")} ({shownInvoices.length})</span>
                <bdi>{doc.Number}</bdi>
              </button>
              <div id="invoice-options" data-expanded={showList}>
              <h2>{history ? all : title} · {shownInvoices.length}</h2>
              <div className="recipient-search">
                <label htmlFor="invoice-search">{t("청구서 번호 또는 청구 월","Invoice number or billing month","رقم الفاتورة أو شهر الفاتورة")}</label>
                <input id="invoice-search" type="search" dir="ltr" ref={searchInput} autoComplete="off" maxLength={128}
                  value={query} onChange={event => setSearch({session, text: event.currentTarget.value})} />
                <div className="recipient-search-feedback">
                  <span role="status" aria-live="polite" aria-atomic="true">
                    {!query ? null : matches.length ? t(`전체 ${shownInvoices.length}건 중 ${matches.length}건`,`${matches.length} of ${shownInvoices.length}`,`${matches.length} من ${shownInvoices.length}`)
                      : t("검색 결과가 없습니다. 청구서 번호나 청구 월을 확인하세요.","No matches. Check the invoice number or billing month.","لا توجد نتائج. تحقق من رقم الفاتورة أو شهر الفاتورة.")}
                  </span>
                  {query && <button type="button" onClick={() => { setSearch(undefined); searchInput.current?.focus(); }}>
                    {t("검색 지우기","Clear search","مسح البحث")}
                  </button>}
                </div>
              </div>
              {matches.map(v => <button type="button" key={v.Number} aria-pressed={v === doc} onClick={() => goTo(v.Number)}>
                <span><bdi dir="ltr">{v.Period}</bdi> {version(v)}</span><strong>{money(v.Total,v.Currency)}</strong>
                <bdi>{v.Number}</bdi><bdi dir="ltr">{v.Issued}</bdi>
                {(v.Lines.length===1 || data.allocations?.[v.Number]) && <bdi className="recipient-service">{v.Lines[0].Service}</bdi>}
              </button>)}
              </div>
            </section>}
            <article id="customer-invoice" tabIndex={-1}>
              <div className="recipient-rail">
              <span className="recipient-stage">{pending ? t("발행 전","Not issued","قبل الإصدار") : next ? t("재발행으로 대체됨","Superseded","تم استبدالها") : previous ? t("재발행 완료","Reissued","أعيد إصدارها") : t("발행 완료","Issued","صدرت")}</span>
              <div className="recipient-summary">
                <div>
                  <span>{t("청구 월","Billing month","شهر الفاتورة")}</span>
                  <h2><bdi dir="ltr">{doc.Period}</bdi></h2>
                </div>
                <div>
                  <span>{pending ? pretax : next ? t("당시 발행 금액","Amount at issue","المبلغ عند الإصدار") : t("최종 청구액","Invoice total","إجمالي الفاتورة")}</span>
                  <strong>{money(doc.Total, doc.Currency)}</strong>
                </div>
              </div>
              {pending ? <p className="recipient-pending">{t("발행 전 명세입니다. 세금과 최종 납부액은 발행 후 확인할 수 있습니다.", "Statement only. Tax and the final amount will appear when the invoice is issued.", "هذا كشف أولي. تظهر الضريبة والمبلغ النهائي عند إصدار الفاتورة.")}</p> : <dl>
                <div><dt>{t("발행사","Issuer","جهة الإصدار")}</dt><dd><bdi>{doc.Issuer}</bdi></dd></div>
                <div><dt>{t("청구서 번호","Invoice number","رقم الفاتورة")}</dt><dd><bdi>{doc.Number}</bdi></dd></div>
                <div><dt>{data.demo && data.discount_line !== undefined && !data.recorded_utc ? t("발행 기록일 (UTC)","Issue recorded (UTC)","تاريخ تسجيل الإصدار (UTC)") : t("최종 발행일","Issue date","تاريخ الإصدار")}</dt><dd><bdi dir="ltr">{doc.Issued}</bdi></dd></div>
                {data.recorded_utc && <div><dt>{t("발행 기록일 (UTC)","Issue recorded (UTC)","تاريخ تسجيل الإصدار (UTC)")}</dt><dd><bdi dir="ltr">{data.recorded_utc}</bdi></dd></div>}
              </dl>}
              {(previous || next) && <div className="recipient-relations">
                {previous && <button type="button" onClick={() => openReissued(previous)}>{t("이전 청구서 보기","View previous invoice","عرض الفاتورة السابقة")} · <bdi>{previous}</bdi></button>}
                {next && <button type="button" onClick={() => openReissued(next)}>{t("재발행본 보기","View replacement","عرض الفاتورة البديلة")} · <bdi>{next}</bdi></button>}
              </div>}
              {filteredOut && <p role="status">{!matches.length
                ? t("현재 청구서로 돌아가려면 검색을 지우세요.","Clear the search to return to this invoice.","امسح البحث للعودة إلى هذه الفاتورة.")
                : t("현재 청구서는 검색 결과에 없습니다. 검색 결과에서 청구서를 선택하거나 검색을 지우세요.","This invoice is outside the results. Select a match or clear the search.","هذه الفاتورة ليست ضمن نتائج البحث. اختر فاتورة من النتائج أو امسح البحث.")}</p>}
              {!filteredOut && (csvKey || caseToken) && <div className="recipient-actions">
              {csvKey && <Download key={csvKey} id={csvKey} csrf={session.csrf} filename={doc.Number.replace(/[^A-Za-z0-9_-]/g, "_").slice(-80)} t={t}
                denied={() => { notify(true); refresh(); }}/>}
              {caseToken && !next && <button className="recipient-ask" type="button" onClick={()=>{
                const heading=document.querySelector<HTMLElement>("#customer-invoice .hb-cases h2");
                heading?.focus({preventScroll:true});
                heading?.scrollIntoView({block:"center"});
              }}>{t("이 문서에 문의하기","Ask about this document","استفسر عن هذا المستند")}</button>}
              </div>}
              {!history && <a href={"#/portal/documents?lang="+locale+suffix}>{t("전체 발행 내역 보기","View all invoices","عرض كل الفواتير")}</a>}
              </div>
              {evidence && <CustomerAllocation value={evidence} t={t}/>}
              <table>
                <thead><tr><th scope="col">{t("상품 및 서비스","Products and services","المنتجات والخدمات")}</th><th scope="col">{t("금액","Amount","المبلغ")}</th></tr></thead>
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
                <tbody>
                  {(adjustments.length>0 || discount) && <tr className="recipient-group"><th scope="rowgroup" colSpan={2}>{t("서비스별 요금","Service charges","رسوم الخدمات")}</th></tr>}
                  {services.map((line,i) => (
                    <tr key={i}><th scope="row">{line.Service==="Invoice correction" && previous && data.demo
                      ? t("정정액","Correction","مبلغ التصحيح")
                      : <bdi>{line.Service}</bdi>}</th><td>{money(line.Amount,doc.Currency)}</td></tr>
                  ))}
                </tbody>
                <tfoot>
                  {!pending && <tr><th scope="row">{t("세금","Tax","الضريبة")}</th><td>{money(doc.Tax,doc.Currency)}</td></tr>}
                  <tr><th scope="row">{pending ? pretax : t("총 청구액","Total","الإجمالي")}</th><td>{money(doc.Total,doc.Currency)}</td></tr>
                </tfoot>
              </table>

              {caseToken && <CasePanel onCompleted={reconcileCompletion} onReissued={openReissued} key={caseToken} session={session} locale={locale} token={caseToken} issued={!pending} archived={!!next} replacement={!!evidence && !!previous}/>}
            </article>
          </div>}
      </main>
    </div>
  );
}

function Download({ id, csrf, filename, t, denied }: {
  id: string; csrf: string; filename: string; t: (ko: string, en: string, ar: string) => string; denied: () => void;
}) {
  const [state, setState] = useState<"idle" | "busy" | "error">("idle");
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => controller.current?.abort(), []);
  async function save() {
    setState("busy");
    controller.current = new AbortController();
    const {signal} = controller.current;
    try {
      const response = await fetch("/api/v1/portal/invoice-csv", {
        method: "POST", credentials: "same-origin", redirect: "error", cache: "no-store", signal,
        headers: {"X-HB-Client":"console", "X-CSRF-Token":csrf, "Content-Type":"application/json"},
        body: JSON.stringify(id),
      });
      if (signal.aborted) return;
      if ([401, 403, 404].includes(response.status)) return denied();
      if (!response.ok || response.headers.get("Content-Type")?.split(";")[0] !== "text/csv") throw Error();
      const file = await response.blob();
      if (signal.aborted) return;
      const a = document.createElement("a");
      a.href = URL.createObjectURL(file);
      a.download = "invoice-" + filename + ".csv";
      a.click();
      window.setTimeout(() => URL.revokeObjectURL(a.href), 1000);
      setState("idle");
    } catch {
      if (!signal.aborted) setState("error");
    }
  }
  return <>
    <button className="recipient-download" type="button" disabled={state === "busy"} onClick={save}>
      <FileIcon download/>{state === "busy" ? t("준비 중…","Preparing…","جارٍ التحضير…") : t("CSV 다운로드","Download CSV","تنزيل CSV")}
    </button>
    {state === "error" && <span role="alert">{t("다운로드할 수 없습니다.","Download unavailable.","تعذّر التنزيل.")}</span>}
  </>;
}
