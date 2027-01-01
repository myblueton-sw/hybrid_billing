import { InternalReview, type ReviewItem } from "./PortfolioInternal";
import { providerNames } from "./provider-names";
import { PortfolioMulti, inScope, summarizeSelection } from "./PortfolioMulti";
import {
  LiveFilterForm,
  useFilterDraft,
} from "../shared/controls/LiveFilterForm";
import { Grid, download, num } from "./PortfolioTable";
import { CostSummary } from "./PortfolioCostSummary";
import { Measures, DetailButton, DetailDrawer, Pager } from "./PortfolioWorkspace";
import type { InvoiceRow } from "./portfolio-model";
import { useEffect, useState } from "react";
import { Button } from "../shared/controls/Button";
import type { Locale } from "../shared/types";
import { AllocationAmounts, CostEvidence } from "./PortfolioEvidence";
import { Command, InvoiceQuestion, InvoiceTarget, type FlowProps } from "./PortfolioFlow";
import {
  clearScope,
  invoiceForLine,
  inspectionParams,
  updateInspection,
  format,
  portfolioHeaders,
  tr,
  type Translator,
  type TrainingInvoice,
} from "./portfolio-model";
import "./split-invoices.css";

function reasons(t: Translator): Record<string, string> {
  return {
    rate: t("Rate", "계약 요율", "التعرفة"),
    quantity: t("Usage", "사용량", "الاستهلاك"),
    discount: t("Discount", "할인", "الخصم"),
  };
}
function Correction({ p, row }: { p: FlowProps; row: TrainingInvoice }) {
  const { t } = p;
  const [amount, edit] = useState("");
  const [topic, choose] = useState("rate");
  const valid = /^[+-]?\d{1,9}(\.\d{1,2})?$/.test(amount.trim());
  const delta = valid ? Math.round(Number(amount) * 100) : 0;
  const disabled = !delta || Math.abs(delta) > 1e10 || row.Base + delta <= 0;
  if (row.Reason)
    return (
      <div className="pf-adjust">
        <strong>
          {row.Pending
            ? t("Awaiting review", "검토자 승인 대기", "بانتظار المراجعة")
            : t("Reissued", "재발행 완료", "أعيد الإصدار")}
        </strong>
        <span>
          {reasons(t)[row.Reason]} · <bdi>{format(row.Delta)} USD</bdi>
        </span>
        <bdi>
          {row.Original} · {format(row.Base)} → {format(row.Base + row.Delta)}{" "}
          USD
        </bdi>
        {row.Pending && (
          <small>
            {t(
              "The invoice reviewer can approve from Home in a separate session.",
              "별도 브라우저에서 청구서 검토자로 로그인한 뒤 홈에서 승인하세요.",
              "يمكن للمراجع الاعتماد من الصفحة الرئيسية في جلسة منفصلة.",
            )}
          </small>
        )}
      </div>
    );
  return (
    <details name="invoice-action" className="pf-adjust">
      <summary>{t("Correct amount", "금액 정정", "تصحيح المبلغ")}</summary>
      <div className="pf-tools">
        <label>
          {t("Reason", "정정 사유", "السبب")}
          <select value={topic} onChange={(e) => choose(e.target.value)}>
            {Object.entries(reasons(t)).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </select>
        </label>
        <label>
          {t("Adjustment (USD)", "증감액 (USD)", "التعديل (USD)")}
          <input
            dir="ltr"
            placeholder="-1.00"
            value={amount}
            onChange={(e) => edit(e.target.value)}
            aria-describedby="adjust-help"
          />
        </label>
        <small id="adjust-help" aria-live="polite">
          {!amount
            ? t(
                "Use a minus sign for a reduction.",
                "차감할 금액은 음수로 입력하세요.",
                "استخدم إشارة السالب للخصم.",
              )
            : disabled
              ? t(
                  "Enter a nonzero adjustment with up to two decimals and a positive final total.",
                  "소수 둘째 자리까지 입력하세요. 증감액은 0이 아니어야 하며 정정 후 금액은 양수여야 합니다.",
                  "أدخل تعديلاً غير صفري حتى منزلتين وإجماليًا موجبًا.",
                )
              : t("After correction", "정정 후 금액", "بعد التصحيح") +
                " " +
                format(row.Total + delta) +
                " USD"}
        </small>
        <Command
          p={p}
          action="correct"
          label={t("Request review", "정정 승인 요청", "طلب المراجعة")}
          disabled={disabled}
          fields={{
            Account: row.Account,
            Customer: row.Customer,
            Number: row.Number,
            Digest: row.Digest,
            Delta: delta,
            Topic: topic,
          }}
        >
          <InvoiceTarget p={p} invoice={row} />
          <span>{reasons(t)[topic]} · <bdi dir="ltr">{format(delta)} USD</bdi></span>
          <strong dir="ltr">
            {format(row.Total)} → {format(row.Total + delta)} USD
          </strong>
        </Command>
      </div>
    </details>
  );
}

function lifecycle(row: InvoiceEntry) {
  return row.Pending
    ? "pending"
    : row.Number !== row.Original
      ? "reissued"
      : "issued";
}
function stateLabels(t: Translator): Record<string, string> {
  return {
    issued: t("Issued", "발행 완료", "صدرت"),
    pending: t("In review", "승인 대기", "قيد المراجعة"),
    reissued: t("Reissued", "재발행", "أعيد الإصدار"),
  };
}
type InvoiceEntry = Omit<InvoiceRow, "Cost">;

function invoiceRows(d: FlowProps["data"]) {
  const lines = new Map((d.Lines ?? []).map((x) => [x.Account, x]));
  const rows: InvoiceEntry[] = d.Detail
    ? (d.Invoices ?? []).map((v) => {
        const x = lines.get(v.Account);
        return {
          ...v,
          Provider: x?.Provider ?? "",
          Name: x?.Name ?? "—",
          Manager: d.Detail!.Manager,
          Client: d.Detail!.Name,
        };
      })
    : (d.InvoiceIndex ?? []);
  return rows;
}
export function InvoiceFilters({ p }: { p: FlowProps }) {
  const rows = invoiceRows(p.data);
  const { data: d, params, t, href } = p;
  const unit = d.Detail?.ID ?? "";
  const initial = {
    q: params.get("q") ?? "",
    customer: unit ? "" : (params.get("customer") ?? ""),
    provider: params.get("provider") ?? "",
    contract: params.get("contract") ?? "",
    account: params.get("account") ?? "",
    business: params.get("business") ?? "",
    "invoice-state": params.get("invoice-state") ?? "",
    manager: params.get("manager") ?? "",
  };
  const [f, set] = useFilterDraft(initial);
  const [open, toggle] = useState(false);
  const choices = d.Detail
    ? rows.map((x) => ({ ...x, Owner: x.Customer, Customer: x.Client }))
    : (d.Choices ?? []);
  const providers = new Map(choices.map((x) => [x.Provider, x.Name]));
  for (const id of initial.provider.split("|")) {
    if (!providers.has(id) && Object.hasOwn(providerNames, id)) {
      providers.set(id, providerNames[id]);
    }
  }
  const customers=new Map(choices.map(x=>[x.Owner,x.Customer]));
  const services=new Map(choices.map(x=>[x.Service,x.Service]));
  const accounts=new Map<string,string>();
  for (const x of choices) {
    if (!inScope(f.provider,x.Provider)) continue;
    const source=d.SourceAccounts?.[x.Account] ?? x.Account;
    accounts.set(source,source);
    if (source!==x.Account && f.account && inScope(f.account,x.Account)) accounts.set(x.Account,x.Account);
  }
  const all = t("All", "전체", "الكل");
  const labels = stateLabels(t);
  const selected = Object.entries(initial)
    .filter(([, value]) => value)
    .map(([key, value]) => {
      if (key === "provider") return summarizeSelection(value, providers);
      if (["customer", "account", "business"].includes(key)) return summarizeSelection(value);
      if (key === "invoice-state" && Object.hasOwn(labels, value))
        return labels[value];
      return value;
    });
  const clear = () => {
    location.hash = href("I01", { unit, ...clearScope, area: "" });
    set({
      ...initial,
      ...clearScope,
      q: "",
      manager: "",
      contract: "",
      "invoice-state": "",
    });
    toggle(false);
  };
  return (
    <LiveFilterForm
      className="pf-report-query"
      onSubmit={(e) => {
        e.preventDefault();
        location.hash = href("I01", {
          unit,
          area: "",
          ...Object.fromEntries(
            Object.entries(f).map(([k, v]) => [k, v.trim()]),
          ),
        });
      }}
    >
      {!unit&&<PortfolioMulti t={t} field="customer" label={t("Customer","고객","العميل")} value={f.customer} options={customers} change={v=>set({...f,customer:v})} />}
      <label>
        {t("Invoice", "청구서 검색", "بحث الفواتير")}
        <input
          type="search"
          data-number=""
          maxLength={48}
          value={f.q}
          placeholder={t(
            "Number or service",
            "번호 또는 서비스명",
            "الرقم أو الخدمة",
          )}
          onChange={(e) => set({ ...f, q: e.target.value })}
        />
      </label>
      <label>
        {t("Contract", "계약", "العقد")}
        <input
          type="search"
          data-contract=""
          list="doc-contracts"
          maxLength={30}
          placeholder={all}
          value={f.contract}
          onChange={(e) => set({ ...f, contract: e.target.value })}
        />
        <datalist id="doc-contracts">
          {[
            ...new Set(
              rows
                .filter(
                  (x) =>
                    x.Contract.toLowerCase().includes(
                      f.contract.toLowerCase(),
                    ) &&
                    (!f.customer || inScope(f.customer,x.Customer)),
                )
                .map((x) => x.Contract),
            ),
          ]
            .slice(0, 40)
            .map((x) => (
              <option key={x}>{x}</option>
            ))}
        </datalist>
      </label>
      <PortfolioMulti t={t} field="provider" label={t("Provider","공급사","المزوّد")} value={f.provider} options={providers} change={v=>set({...f,provider:v})} />
      <label>
        {t("Status", "상태", "الحالة")}
        <select
          data-filter="state"
          value={f["invoice-state"]}
          onChange={(e) => set({ ...f, "invoice-state": e.target.value })}
        >
          <option value="">{all}</option>
          {Object.entries(stateLabels(t)).map(([id, name]) => (
            <option value={id} key={id}>
              {name}
            </option>
          ))}
        </select>
      </label>
      <div className="pf-query-actions">
        <Button
          data-more=""
          aria-expanded={open}
          aria-controls="doc-extra"
          onClick={() => toggle(!open)}
        >
          {t("More filters", "추가 필터", "فلاتر أكثر")}
          {[f.business, f.account, f.manager].some(Boolean) &&
            " (" +
              [f.business, f.account, f.manager].filter(Boolean).length +
              ")"}
        </Button>
        <Button data-reset="" onClick={clear}>
          {t("Reset", "초기화", "إعادة ضبط")}
        </Button>
      </div>
      <div id="doc-extra" hidden={!open} className="pf-report-more">
        <PortfolioMulti t={t} field="account" label={t("Billing account","청구 계정","حساب الفوترة")} value={f.account} options={accounts} change={v=>set({...f,account:v})} />
        <PortfolioMulti t={t} field="business" label={t("Business service","업무 서비스","خدمة الأعمال")} value={f.business} options={services} change={v=>set({...f,business:v})} />
        {!unit && (
          <label>
            {t("Owner", "담당자", "المسؤول")}
            <select
              data-filter="manager"
              value={f.manager}
              onChange={(e) => set({ ...f, manager: e.target.value })}
            >
              <option value="">{all}</option>
              {[...new Set(rows.map((x) => x.Manager))].sort().map((x) => (
                <option key={x}>{x}</option>
              ))}
            </select>
          </label>
        )}
      </div>
      {selected.length > 0 && (
        <small className="pf-query-note">
          {t("Applied", "적용 중", "مطبق")} · {selected.join(" · ").replaceAll("|", ", ")}
        </small>
      )}
    </LiveFilterForm>
  );
}

export function SplitInvoices(p: FlowProps) {
  const { data: d, href, t, params } = p;
  const identity = (v: Pick<InvoiceRow, "Customer" | "Contract" | "Service" | "Account" | "Number">) =>
    JSON.stringify([v.Customer, v.Contract, v.Service, v.Account, v.Number]);
  const [selection, setSelection] = useState(() => {
    if (!d.Detail) return;
    const scope = inspectionParams();
    const contract = scope.get("inspect-contract") ?? scope.get("contract");
    const target = d.Invoices?.find(v =>
      v.Account === scope.get("inspect") && v.Contract === contract &&
      v.Number === scope.get("document"));
    return target ? identity(target) : undefined;
  });
  function choose(row?: InvoiceEntry) {
    setSelection(row && identity(row));
    updateInspection({
      inspect: row?.Account,
      "inspect-contract": row?.Contract === params.get("contract") ? undefined : row?.Contract,
      document: row?.Number,
    });
  }
  const rows = invoiceRows(d);
  const find = (key: string) => (params.get(key) ?? "").trim().toLowerCase();
  const filtered = rows.filter(
    (r) =>
      inScope(find("provider"),r.Provider) &&
      (inScope(find("account"),r.Account) || inScope(find("account"),d.SourceAccounts?.[r.Account] ?? "")) &&
      inScope(find("business"),r.Service) &&
      (!find("manager") || r.Manager.toLowerCase() === find("manager")) &&
      (!find("invoice-state") || lifecycle(r) === find("invoice-state")) &&
      r.Contract.toLowerCase().includes(find("contract")) &&
      [r.Number, r.Original, r.Name, r.Service, r.Account].some((v) =>
        v.toLowerCase().includes(find("q")),
      ),
  );
  const groups = new Map<string, InvoiceEntry[]>();
  for (const r of filtered) {
    const key = d.Detail ? r.Contract : r.Customer;
    const group = groups.get(key) ?? [];
    group.push(r);
    groups.set(key, group);
  }
  const sorted = [...groups].sort(([a], [b]) => a.localeCompare(b));
  const pages = Math.ceil(sorted.length / 20);
  const page = Math.max(
    1,
    Math.min(pages, parseInt(find("invoice-page")) || 1),
  );
  const total = (entries: InvoiceEntry[]) =>
    entries.reduce((sum, row) => sum + row.Total, 0);
  const adjustment = (entries: InvoiceEntry[]) =>
    entries.reduce((sum, row) => sum + row.Total - row.Base, 0);
  const labels = stateLabels(t);
  const money = t("Charges", "청구액", "الرسوم");
  const change = t("Adjustments", "정정 금액", "التعديلات");
  const count = t("Invoices", "청구서", "الفواتير");
  const contract = t("Contract", "계약", "العقد");
  const number = t("Invoice number", "청구서 번호", "رقم الفاتورة");
  const client = t("Customer", "고객", "العميل");
  const provider = t("Provider", "공급사", "المزوّد");
  const account = d.SourceAccounts ? t("Allocation ID", "배분 ID", "معرّف التوزيع") : t("Account", "청구 계정", "الحساب");
  const service = t("Business service", "업무 서비스", "خدمة الأعمال");
  const status = t("Status", "상태", "الحالة");
  const lone = !!d.Detail && filtered.length === 1;
  const current = d.Detail && (lone ? filtered[0] : filtered.find(r => identity(r) === selection));
  const line = current && d.Lines?.find(x => x.Account === current.Account);
  const doc = line && invoiceForLine(d, line);
  const badge = (s: string, entries?: InvoiceEntry[]) => (
    <span className="pf-state" data-state={s}>
      {labels[s]}
      {entries &&
        s !== "issued" &&
        " · " + entries.filter((x) => lifecycle(x) === s).length}
    </span>
  );
  const showStates=filtered.some(row=>lifecycle(row)!=="issued");
  const adjusted = filtered.some(row => row.Total !== row.Base);
  const primary = t("Total billed", "청구 합계", "إجمالي الفواتير");
  return (
    <>
      {d.Detail && (
        <div className="pf-row pf-customer">
          <h2>
            {d.Detail.Name} <small>{d.Detail.ID}</small>
          </h2>
          <a href={href("I01", { ...clearScope, area: "" })}>
            {t("Change customer", "고객 변경", "تغيير العميل")} ›
          </a>
        </div>
      )}
      {(d.Detail ? !lone : groups.size !== 1) && <Measures
        items={[
          [primary, total(filtered), "USD"],
          [
            t("Contracts", "계약 수", "العقود"),
            new Set(filtered.map((r) => r.Contract)).size,
            "count",
          ],
          [count, filtered.length, "count"],
          ...(adjusted ? [[change, adjustment(filtered), "change"] as [string, number, "change"]] : []),
        ]}
      />}
      <div className="pf-inspect pf-invoice-list">
      <section className="pf-list">
        <div className="pf-row">
          <h2>
            {d.Detail
              ? t("Invoices by contract", "계약별 청구서", "الفواتير حسب العقد")
              : t(
                  "Invoices by customer",
                  "고객별 청구서",
                  "الفواتير حسب العميل",
                )}{" "}
            <small><bdi>{filtered.length.toLocaleString()}</bdi>{t("", "건", "")} · USD</small>
          </h2>
          <div className="pf-tools">
            {d.Detail && (
              <a href={href("I01", { unit: "" }, true)}>
                ‹ {t("Back to list", "목록으로", "العودة للقائمة")}
              </a>
            )}
            <Button
              data-export=""
              blocked={!filtered.length}
              onClick={() =>
                download(
                  [
                    client,
                    "ID",
                    contract,
                    provider,
                    account,
                    service,
                    number,
                    status,
                    change + " USD",
                    money + " USD",
                  ],
                  filtered.map((r) => [
                    r.Client,
                    r.Customer,
                    r.Contract,
                    r.Name,
                    r.Account,
                    r.Service,
                    r.Number,
                    labels[lifecycle(r)],
                    format(r.Total - r.Base),
                    format(r.Total),
                  ]),
                  d.Tenant + "-" + d.Month + "-invoices",
                )
              }
            >
              {t("Download CSV", "CSV 다운로드", "تنزيل CSV")}
            </Button>
          </div>
        </div>
        {!d.Detail ? (
          <Grid
            title={count}
            total={groups.size}
            t={t}
            head={[
              client,
              contract,
              count,
              t("Owner", "담당자", "المسؤول"),
              ...(adjusted ? [change] : []),
              money,
              ...(showStates?[status]:[]),
            ]}
            rows={sorted
              .slice((page - 1) * 20, page * 20)
              .map(([key, group]) => ({
                id: key,
                cells: [
                  <a href={href("I01", { unit: key }, true)}>
                    {group[0].Client}
                    <small>{key}</small>
                  </a>,
                  <bdi className="pf-num">
                    {new Set(group.map((x) => x.Contract)).size}
                  </bdi>,
                  <bdi className="pf-num">{group.length}</bdi>,
                  group[0].Manager,
                  ...(adjusted ? [num(adjustment(group), true)] : []),
                  num(total(group)),
                  ...(showStates?[badge(
                    group.some((x) => x.Pending)
                      ? "pending"
                      : group.some((x) => x.Original !== x.Number)
                        ? "reissued"
                        : "issued",
                    group,
                  )]:[]),
                ],
              }))}
          />
        ) : lone && doc && doc.Number === current?.Number ? null : !filtered.length ? (
          <p role="status">
            {t(
              "No matching invoices. Reset the filters.",
              "일치하는 청구서가 없습니다. 필터를 초기화하세요.",
              "لا توجد فواتير مطابقة. أعد ضبط الفلاتر.",
            )}
          </p>
        ) : (
          sorted.map(([key, group]) => (
            <details className="pf-contract-set" open key={key}
              onToggle={e => {
                if (!e.currentTarget.open && current?.Contract === key) choose(undefined);
              }}>
              <summary>
                <strong>
                  {contract} <bdi>{key}</bdi>
                </strong>
                <small>
                  {group.length}
                  {t(" invoices", "건", " فواتير")}
                </small>
                <bdi dir="ltr">{format(total(group))} USD</bdi>
              </summary>
              <Grid
                title={key}
                total={filtered.length}
                t={t}
                head={[provider, service, number, status, money + " (USD)"]}
                rows={group.map((r) => ({
                  id: r.Account,
                  cells: [
                    <>
                      <bdi>{r.Name}</bdi>
                      <small>{d.SourceAccounts?.[r.Account] ?? r.Account}</small>
                    </>,
                    r.Service,
                    <DetailButton
                      active={current === r}
                      select={() => choose(current === r ? undefined : r)}
                    >
                      <bdi>{r.Number}</bdi>
                    </DetailButton>,
                    badge(lifecycle(r)),
                    num(r.Total),
                  ],
                }))}
              />
            </details>
          ))
        )}
        {!d.Detail && (
          <Pager
            t={t}
            page={page}
            count={pages}
            go={(n) => {
              location.hash = href("I01", { "invoice-page": String(n) }, true);
            }}
          />
        )}
      </section>
      {current && (!doc || doc.Number !== current.Number) && (
        <p role="alert">{t("Invoice and settlement do not match. Refresh to check the document.", "청구서와 정산 내역이 일치하지 않습니다. 새로 고침 후 확인하세요.", "الفاتورة لا تطابق التسوية. حدّث الصفحة للتحقق.")}</p>
      )}
      {current && doc && line && doc.Number === current.Number && (
        <DetailDrawer
          key={identity(current)}
          title={lone ? current.Number : current.Client}
          subtitle={<><bdi>{current.Name}</bdi> · <bdi>{current.Service}</bdi> · <bdi>{d.Month}</bdi> · <bdi>{current.Contract}</bdi></>}
          close={lone ? undefined : () => choose(undefined)}
          t={t}
        >
          <div className="pf-row">
            {!lone && <strong><bdi>{current.Number}</bdi></strong>}
            {badge(lifecycle(current))}
          <small>
            {d.Published && current.Customer === "C0001"
              ? t(
                  "Published to customer portal",
                  "고객 포털에 공개됨",
                  "منشورة في البوابة",
                )
              : t("Internal only", "내부 조회 전용", "للاستخدام الداخلي")}
          </small>
          </div>
          <CostSummary p={p} items={[
            [money, doc.Total],
            [t("Cost", "원가", "التكلفة"), line.Cost],
            ...(doc.Total !== doc.Base ? [[change, doc.Total - doc.Base] as [string, number]] : []),
          ]} />
          <details className="pf-evidence">
            <summary>{t("Calculation", "계산 내역", "تفاصيل الحساب")}</summary>
            <AllocationAmounts p={p} row={line} base={doc.Base} />
          </details>
          <CostEvidence p={p} row={line} />
          <details className="pf-evidence">
            <summary>{t("Issue history", "발행 이력", "سجل الإصدار")}</summary>
            <p>
              <bdi>{current.Original}</bdi> ·{" "}
              <bdi>{d.IssuedAt.slice(0, 16).replace("T", " ")} UTC</bdi>
            </p>
            {current.Original !== current.Number && <p>{labels.reissued} · <bdi>{current.Number}</bdi></p>}
          </details>
          {d.Training && d.Final && <Correction p={p} row={doc} />}
          {!d.Final && (
            <a href={href("B08", { unit: "" })}>
              {t(
                "Close the month to correct",
                "월 마감 후 정정 가능",
                "أقفل الشهر للتصحيح",
              )}{" "}
              ›
            </a>
          )}
          {d.CanInquire && (
            <details name="invoice-action" className="pf-adjust">
              <summary>
                {t(
                  "Record a demo inquiry",
                  "데모 문의 접수",
                  "تسجيل استفسار تجريبي",
                )}
              </summary>
              <InvoiceQuestion {...p} invoice={doc} />
            </details>
          )}
        </DetailDrawer>
      )}
      </div>
    </>
  );
}
export function CorrectionReview({
  l,
  csrf,
  signOut,
}: {
  l: Locale;
  csrf: string;
  signOut: () => void;
}) {
  const t = tr(l);
  const [data, set] = useState<{
    Pending: TrainingInvoice[];
    Version: string;
  }>();
  const [queue, setQueue] = useState<{Internal: ReviewItem[] | null; InternalVersion: string} | null>();
  const [revision, refresh] = useState(0);
  useEffect(() => {
    const ac = new AbortController();
    setQueue(undefined);
    void fetch("/api/v1/demo/portfolio?internal=pending", {
      redirect: "error", headers: portfolioHeaders(csrf), signal: ac.signal,
    }).then(async response => {
      if (!response.ok) throw Error();
      const result = await response.json();
      if (!ac.signal.aborted) setQueue(result);
    }).catch(() => {
      if (!ac.signal.aborted) setQueue(null);
    });
    return () => ac.abort();
  }, [csrf, revision]);
  const [busy, wait] = useState(false);
  const [error, fail] = useState(false);
  async function load(row?: TrainingInvoice) {
    wait(true);
    fail(false);
    try {
      const v = await fetch("/api/v1/demo/portfolio", {
        method: row ? "POST" : "GET",
        redirect: "error",
        headers: portfolioHeaders(csrf),
        body: row
          ? JSON.stringify({
              Action: "approve",
              Account: row.Account,
              Number: row.Number,
              Digest: row.Digest,
              Customer: row.Customer,
              Month: row.Month,
              Version: data?.Version,
            })
          : undefined,
      });
      if (!v.ok) throw Error();
      set(await v.json());
    } catch {
      fail(true);
      set(undefined);
    } finally {
      wait(false);
    }
  }
  useEffect(() => {
    void load();
  }, [csrf]);
  return (
    <main className="pf pf-review" lang={l} dir={l === "ar" ? "rtl" : "ltr"}>
      <div className="pf-row">
        <h1>{t("Internal cost statements and corrections", "내부 부담 명세서 및 정정 검토", "مراجعة كشوف التكاليف الداخلية والتصحيحات")}</h1>
        <div className="pf-tools">
          <Button onClick={() => { refresh(x => x+1); void load(); }} blocked={busy}>
            {t("Refresh", "새로 고침", "تحديث")}
          </Button>
          <Button onClick={signOut}>
            {t("Sign out", "로그아웃", "تسجيل الخروج")}
          </Button>
        </div>
      </div>
      <section className="pf-list pf-invoices">
        {error && (
          <p role="alert">
            {t("Correction review unavailable.", "정정 검토 목록을 불러오지 못했습니다.", "تعذر تحميل مراجعات التصحيح.")}
          </p>
        )}
        {queue === null && <p role="alert">{t("Internal cost statements are unavailable for review.", "내부 부담 명세서 검토 목록을 불러오지 못했습니다.", "تعذّر تحميل كشوف التكاليف الداخلية للمراجعة.")}</p>}
        {queue && !queue.Internal?.length && <p role="status">{t("No internal cost statements awaiting approval", "승인 대기 중인 내부 부담 명세서가 없습니다.", "لا توجد كشوف تكاليف داخلية بانتظار الاعتماد.")}</p>}
        {queue?.Internal?.map(row => <InternalReview key={row.Digest} row={row} csrf={csrf} version={queue.InternalVersion} t={t} reload={() => refresh(x => x+1)} />)}
        {data?.Pending.length === 0 && (
          <p role="status">
            {t(
              "No pending corrections",
              "승인 대기 중인 정정 요청이 없습니다.",
              "لا توجد تصحيحات معلقة.",
            )}
          </p>
        )}
        {data?.Pending.map((row) => (
          <div className="pf-row" key={row.Number}>
            <div>
              <h2>
                {row.Number} · {row.Month}
              </h2>
              <p>
                Mirae · {row.Customer} · {row.Contract} · {row.Account}
              </p>
              <p>
                {reasons(t)[row.Reason]} · <bdi>{format(row.Delta)} USD</bdi>
              </p>
            </div>
            <strong dir="ltr">
              {format(row.Base)} → {format(row.Base + row.Delta)} USD
            </strong>
            <Button
              variant="primary"
              blocked={busy}
              onClick={() => void load(row)}
            >
              {t(
                "Approve and reissue",
                "승인 및 재발행",
                "اعتماد وإعادة إصدار",
              )}
            </Button>
          </div>
        ))}
      </section>
    </main>
  );
}
