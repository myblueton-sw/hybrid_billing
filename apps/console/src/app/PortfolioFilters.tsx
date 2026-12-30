import { PortfolioMulti, inScope, summarizeSelection } from "./PortfolioMulti";
import {
  LiveFilterForm,
  useFilterDraft,
} from "../shared/controls/LiveFilterForm";
import { useId, useRef, useState } from "react";
import { Button } from "../shared/controls/Button";
import { format, periods, clearScope, type Panel } from "./portfolio-model";

export function PortfolioFilters({
  data: d,
  t,
  params,
  screen,
  href,
  names,
  pending,
}: Panel & { pending: boolean }) {
  const m = d.Profile === "msp";
  const compact = ["B08", "I01", "B03", "S03", "S04"].includes(screen) || (screen === "R01" && params.get("analysis") === "ai");
  const sources = ["S03", "S04"].includes(screen) || (screen === "B03" && m);
  const list =
    ["O04", "O01", "U04", "O03", "S01", "B08", "I01"].includes(screen) ||
    (screen === "B03" && d.Profile === "group") ||
    (screen === "R01" && params.get("analysis") === "changes");
  const init = (key: string) => params.get(key) ?? "";
  const applied = {
    provider: init("provider"),
    account: init("account"),
    business: init("business"),
    customer: m ? init("customer") || init("area") : "",
    q: list ? init("q") : "",
    state: list ? init("state") : "",
    manager: list ? init("manager") : "",
    sort: list ? init("sort") : "",
    keyword: sources ? init("keyword") : "",
  };
  const [f, set] = useFilterDraft(applied);
  const [open, toggle] = useState(false);
  const uid = useId();
  const trigger = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const choices = d.Choices ?? [];
  const other = sources && screen !== "B03" ? (d.Supplemental ?? []) : [];
  const providers = new Map(choices.map((x) => [x.Provider, x.Name]));
  for (const x of other)
    providers.set(
      x.Provider,
      x.Name +
        " · " +
        t("Excluded from billing", "청구 제외", "مستبعد من الفوترة"),
    );
  const customers=new Map(choices.map(x=>[x.Owner,x.Customer]));
  const services=new Map(choices.map(x=>[x.Service,x.Service]));
  const accounts=new Map<string,string>();
  for (const x of [...choices,...other]) {
    if (!inScope(f.provider,x.Provider)) continue;
    const source=d.SourceAccounts?.[x.Account] ?? x.Account;
    accounts.set(source,source);
    if (source!==x.Account && f.account && inScope(f.account,x.Account)) accounts.set(x.Account,x.Account);
  }
  const resultOnly = !!(
    applied.manager ||
    applied.state ||
    applied.q ||
    screen === "U04"
  );
  const count = Object.values(applied).filter(Boolean).length;

  const all = t("All", "전체", "الكل");
  const first = d.Month === periods[0];
  const ranked = m && screen === "O04" && !first;

  const input = m ? <PortfolioMulti t={t} field="customer" label={t("Customer","고객","العميل")} value={f.customer} options={customers} change={v=>set({...f,customer:v})} first/> : <PortfolioMulti t={t} field="account" label={t("Billing account","청구 계정","حساب الفوترة")} value={f.account} options={accounts} change={v=>set({...f,account:v})} first/>;
  const reset = () => {
    set({
      ...applied,
      ...clearScope,
      q: "",
      state: "",
      manager: "",
      sort: "",
      keyword: "",
    });
    location.hash = href(screen, {
      ...clearScope,
      group: init("group"),
      ...(m ? { area: "" } : {}),
    });
  };
  const states = Object.keys(d.States);
  if (f.state && !states.includes(f.state)) states.push(f.state);
  const area = d.Profile === "group" || d.Profile === "single_enterprise" ? init("area") : "";
  const units = new Map(d.Units?.map(u => [u.ID, u.Name]));
  const active = [
    area && summarizeSelection(area, new Map(area.split("|").map(id => [id, units.get(id) ?? names[id] ?? id]))),
    summarizeSelection(applied.provider, providers),
    summarizeSelection(applied.account),
    summarizeSelection(applied.business),
    summarizeSelection(applied.customer),
    applied.keyword,
    applied.q,
    names[applied.state] ?? applied.state,
    applied.manager,
  ].filter(Boolean);
  return (
    <div className="pf-scope">
      <LiveFilterForm
        className="pf-directory pf-query"
        data-compact={compact}
        onSubmit={(e) => {
          e.preventDefault();
          const next = Object.fromEntries(
            Object.entries(f).map(([k, v]) => [k, v.trim()]),
          );
          location.hash = href(screen, {
            ...next,
            ...(m ? { area: "" } : {}),
            group: init("group"),
          });
        }}
        onKeyDown={(e) => {
          if (e.key === "Escape" && open) {
            e.preventDefault();
            toggle(false);
            trigger.current?.focus();
          }
        }}
      >
        {input}
        <Button
          ref={trigger}
          className="pf-reveal"
          aria-expanded={open}
          aria-controls={uid}
          onClick={() => {
            toggle(!open);
            if (!open)
              requestAnimationFrame(() =>
                panel.current?.querySelector<HTMLElement>("button,select")?.focus(),
              );
          }}
        >
          {t("Filters", "필터", "الفلاتر")} ({count})
        </Button>
        <div ref={panel} className="pf-fields" id={uid} data-expanded={open}>
          <PortfolioMulti t={t} field="provider" label={t("Provider","공급사","المزوّد")} value={f.provider} options={providers} change={v=>set({...f,provider:v})} />
          {m&&<PortfolioMulti t={t} field="account" label={t("Billing account","청구 계정","حساب الفوترة")} value={f.account} options={accounts} change={v=>set({...f,account:v})} />}
          <PortfolioMulti t={t} field="business" label={t("Business service","업무 서비스","خدمة الأعمال")} value={f.business} options={services} change={v=>set({...f,business:v})} />
          {sources && (
            <label>
              {t("Service or SKU", "서비스명 또는 SKU", "الخدمة أو SKU")}
              <input
                data-source-search=""
                type="search"
                maxLength={60}
                value={f.keyword}
                onChange={(e) => set({ ...f, keyword: e.target.value })}
              />
            </label>
          )}
          {list && (
            <>
              {(!m || screen === "I01") && (
                <label>
                  {m
                    ? t("Document", "문서 번호", "المستند")
                    : t("Name or ID", "이름 또는 ID", "الاسم أو المعرّف")}
                  <input
                    type="search"
                    maxLength={40}
                    value={f.q}
                    onChange={(e) => set({ ...f, q: e.target.value })}
                  />
                </label>
              )}
              {!(m && screen === "I01") &&
                screen !== "U04" &&
                (states.length > 1 || f.state) && (
                  <label>
                    {t("Status", "상태", "الحالة")}
                    <select
                      data-filter="state"
                      value={f.state}
                      onChange={(e) => set({ ...f, state: e.target.value })}
                    >
                      <option value="">{all}</option>
                      {states.map((v) => (
                        <option key={v} value={v}>
                          {names[v]}
                        </option>
                      ))}
                    </select>
                  </label>
                )}
              {m && (
                <label>
                  {t("Owner", "담당자", "المسؤول")}
                  <select
                    data-filter="manager"
                    value={f.manager}
                    onChange={(e) => set({ ...f, manager: e.target.value })}
                  >
                    <option value="">{all}</option>
                    {Array.from({ length: 10 }, (_, i) => (
                      <option key={i}>
                        {"OPS-" + String(i + 1).padStart(2, "0")}
                      </option>
                    ))}
                  </select>
                </label>
              )}
              <label>
                {t("Sort", "정렬", "ترتيب")}
                <select
                  data-filter="sort"
                  value={f.sort || (ranked ? "growth" : "")}
                  onChange={(e) => set({ ...f, sort: e.target.value })}
                >
                  <option value={ranked ? "priority" : ""}>
                    {t("Priority", "우선순위", "الأولوية")}
                  </option>
                  <option value="cost">
                    {t("Highest cost", "비용 높은 순", "الأعلى تكلفة")}
                  </option>
                  {!first && (
                    <option value="growth">
                      {t(
                        "Largest cost increase",
                        "원가 증가액 순",
                        "أكبر زيادة في التكلفة",
                      )}
                    </option>
                  )}
                  <option value="name">{t("Name", "이름순", "الاسم")}</option>
                  <option value="id">ID</option>
                </select>
              </label>
            </>
          )}
        </div>
        <Button data-reset="" onClick={reset}>
          {t("Reset", "초기화", "إعادة ضبط")}
        </Button>
      </LiveFilterForm>
      {!pending && (!!count || !!area) && (
        <div className="pf-match" role="status">
          <span>{active.join(" · ").replaceAll("|", ", ")}</span>
          {!sources && !compact && !(list && d.Matches === 1) && (
            <>
              {resultOnly ? (
                <span>
                  {t("Matches", "조회 결과", "مطابق")}{" "}
                  <bdi>
                    {d.Matches.toLocaleString()} / {d.Total.toLocaleString()}
                  </bdi>
                </span>
              ) : (
                <span>
                  {d.SourceAccounts ? t("Allocations", "배분 항목", "التوزيعات") : t("Billing accounts", "청구 계정", "حسابات الفوترة")}{" "}
                  <bdi>
                    {d.AccountCount.toLocaleString()} /{" "}
                    {d.WholeAccounts.toLocaleString()}
                  </bdi>
                </span>
              )}
              <strong>
                {t(
                  "Selected scope cost",
                  "선택 범위 원가",
                  "تكلفة النطاق المحدد",
                )}{" "}
                <bdi dir="ltr">
                  {format(list ? d.Filtered.Cost : d.Summary.Cost)} USD
                </bdi>
              </strong>
            </>
          )}
          {!compact && (
            <span>
              {t(
                "Total cost before filters",
                "필터 적용 전 원가",
                "إجمالي التكلفة قبل التصفية",
              )}{" "}
              <bdi dir="ltr">{format(d.Whole.Cost)} USD</bdi>
            </span>
          )}
        </div>
      )}
    </div>
  );
}
