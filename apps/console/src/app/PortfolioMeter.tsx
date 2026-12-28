import { useEffect, useState } from "react";
import { Button } from "../shared/controls/Button";
import { useToast } from "../shared/toast/Toast";
import { Command, type FlowProps } from "./PortfolioFlow";
import { PortfolioMulti } from "./PortfolioMulti";
import { Grid, num } from "./PortfolioTable";
import { format, portfolioHeaders, type Account, type Translator } from "./portfolio-model";

function policyName(t: Translator, key: string) {
  return key === "equal"
    ? t("Equal per customer", "고객별 균등", "بالتساوي بين العملاء")
    : t("By usage", "사용량 비례", "حسب الاستهلاك");
}

type Totals = Record<"Contract" | "Customer" | "Month", number>;
type Comparison = { Before: Totals; After: Totals };

export function Pricing({ p, rows }: { p: FlowProps; rows: Account[] }) {
  const { data: d, t } = p;
  const customers = new Map<string, string>();
  const contracts = new Map<string, Set<string>>();
  for (const row of rows) {
    customers.set(row.Owner, row.Customer + " · " + row.Owner);
    if (!contracts.has(row.Owner)) contracts.set(row.Owner, new Set());
    contracts.get(row.Owner)?.add(row.Contract);
  }
  const chosen = p.params.get("pricing-contract");
  const first = [...customers.keys()].sort()[0];
  const initial = rows.find((r) => r.Contract === chosen) ??
    rows.find((r) => r.Owner === first) ?? rows[0];
  if (!initial || !d.Policy || !d.ContractRates) return null;
  return <PricingForm p={p} customers={customers} contracts={contracts}
    originalPolicy={d.Policy} rates={d.ContractRates} initial={initial} />;
}

function PricingForm({ p, customers, contracts, originalPolicy, rates, initial }: {
  p: FlowProps;
  customers: Map<string, string>;
  contracts: Map<string, Set<string>>;
  originalPolicy: string;
  rates: Record<string, number>;
  initial: Account;
}) {
  const { data: d, t, csrf } = p;
  const toast = useToast();
  const [owner, setOwner] = useState(initial.Owner);
  const options = [...(contracts.get(owner) ?? [])].sort();
  const [contract, setContract] = useState(p.params.get("pricing-contract") === initial.Contract ? initial.Contract : options[0]);
  const [rate, setRate] = useState(String(rates[contract]));
  const [policy, setPolicy] = useState(originalPolicy);
  const [result, setResult] = useState<{ key: string; value?: Comparison }>();
  const valid = /^([0-9]{1,2}|100)$/.test(rate);
  const changed = policy !== originalPolicy || Number(rate) !== rates[contract];
  const fields = { Customer: owner, Contract: contract, Rate: Number(rate), Policy: policy };
  const key = valid ? JSON.stringify({
    Action: "preview-pricing", Version: d.Version, Month: d.Month, ...fields,
  }) : "";
  useEffect(() => {
    if (!key) return;
    const ac = new AbortController();
    const timer = window.setTimeout(async () => {
      try {
        const response = await fetch("/api/v1/demo/portfolio", {
          method: "POST", headers: portfolioHeaders(csrf), body: key,
          signal: ac.signal, redirect: "error",
        });
        if (!response.ok) throw Error();
        const value: Comparison = await response.json();
        if (!ac.signal.aborted) setResult({ key, value });
      } catch {
        if (!ac.signal.aborted) setResult({ key });
      }
    }, 180);
    return () => { window.clearTimeout(timer); ac.abort(); };
  }, [key, csrf]);
  const preview = result?.key === key ? result.value : undefined;
  const choose = (id: string) => {
    setContract(id);
    setRate(String(rates[id]));
  };
  const label = t("Shared cost allocation", "공통 비용 배분", "توزيع التكاليف المشتركة");
  const customer = t("Customer", "고객", "العميل");
  const contractLabel = t("Contract", "계약", "العقد");
  const scope = [
    ["Contract", contractLabel + " · " + contract],
    ["Customer", customer + " · " + owner],
    ["Month", t("All customers", "전체 고객", "جميع العملاء") + " · " + d.Month],
  ] as const;
  const title = t("Estimated charges", "예상 청구액", "الرسوم المتوقعة");
  const comparison = (
    <Grid title={title} t={t}
      head={[t("Scope", "적용 범위", "النطاق"), t("Current", "변경 전", "الحالي"), t("Proposed", "변경 후", "المقترح"), t("Difference", "차액", "الفرق")]}
      rows={scope.map(([id, name]) => ({ id, cells: [name, num(preview?.Before[id] ?? null),
        num(preview?.After[id] ?? null), num(preview ? preview.After[id] - preview.Before[id] : null, true)] }))}
    />
  );
  return (
    <section className="pf-pricing" aria-label={title}>
      <div className="pf-row">
        <h2>{title} <small>{d.Month} · USD</small></h2>
        <span role="status">{changed
          ? t("Unsaved changes", "저장 전 미리보기", "تغييرات غير محفوظة")
          : t("Open month", "정산 전", "قبل التسوية")}</span>
      </div>
      <div className="pf-tools pf-pricing-fields">
        <PortfolioMulti single field="pricing-owner" label={customer} t={t}
          options={customers} value={owner} change={(id) => {
            setOwner(id);
            choose([...(contracts.get(id) ?? [])].sort()[0]);
          }} />
        <label>{contractLabel}
          <select data-price-contract="" value={contract} onChange={(e) => choose(e.target.value)}>
            {options.map((id) => <option key={id}>{id}</option>)}
          </select>
        </label>
        <label>{t("Markup (%)", "계약 가산율 (%)", "نسبة الزيادة (%)")}
          <input data-rate="" type="number" dir="ltr" min="0" max="100" step="1" value={rate}
            aria-invalid={!valid} onChange={(e) => setRate(e.target.value)} />
        </label>
        <label>{label}
          <select data-policy="" value={policy} onChange={(e) => setPolicy(e.target.value)}>
            {["usage", "equal"].map((id) => <option key={id} value={id}>{policyName(t, id)}</option>)}
          </select>
        </label>
      </div>
      <small>{t(
        "Markup applies to the selected contract. Shared cost policy applies to all customers this month. Amounts include all allocations, regardless of filters.",
        "가산율은 선택한 계약에만, 공통 비용 배분은 이 달의 전체 고객에게 적용됩니다. 아래 금액은 조회 필터와 관계없이 각 범위의 전체 금액입니다.",
        "تسري نسبة الزيادة على العقد المحدد فقط، وسياسة التوزيع على جميع عملاء الشهر. تشمل المبالغ كل التوزيعات بصرف النظر عن عوامل التصفية.",
      )}</small>
      <div aria-live="polite" aria-busy={valid && result?.key !== key}>
        {!valid ? <p role="alert">{t("Enter a whole percentage from 0 to 100.", "가산율은 0부터 100까지 정수로 입력하세요.", "أدخل نسبة صحيحة بين 0 و100.")}</p>
          : result?.key === key && !preview ? <p role="alert">{t("Refresh to recalculate.", "새로 고침 후 다시 계산하세요.", "حدّث الصفحة لإعادة الحساب.")}</p>
          : comparison}
      </div>
      <div className="pf-tools pf-pricing-actions">
        <Button type="button" size="compact" blocked={!changed && valid}
          onClick={() => { setRate(String(rates[contract])); setPolicy(originalPolicy); }}>
          {t("Revert changes", "변경 취소", "التراجع عن التغييرات")}
        </Button>
        <Command p={p} action="pricing" label={t("Save changes", "변경 저장", "حفظ التغييرات")}
          fields={fields} disabled={!preview || !changed} onComplete={() => {
            toast.show({ tone: "success", message: t("Pricing saved.", "청구 설정을 저장했습니다.", "تم حفظ إعدادات الفوترة.") });
            location.hash = p.href("B03", { "pricing-contract": contract }, true);
            p.reload();
          }}>
          <strong><bdi>{customers.get(owner)}</bdi> · <bdi>{d.Month}</bdi> · USD</strong>
          {Number(rate) !== rates[contract] && <span>
            {t("Contract markup", "계약 가산율", "نسبة الزيادة التعاقدية")} · <bdi>{contract}</bdi> · <bdi dir="ltr">{rates[contract]}% → {rate}%</bdi>
          </span>}
          {policy !== originalPolicy && <span>{t("All customers", "전체 고객", "جميع العملاء")} · {label} · {policyName(t, originalPolicy)} → {policyName(t, policy)}</span>}
          {preview && comparison}
        </Command>
      </div>
    </section>
  );
}

export function MeterDetails({ p, account }: { p: FlowProps; account: string }) {
  const { data: d, t } = p;
  const x = d.Evidence?.[account];
  if (!x) return null;
  const units = (v: number) => (v / 1000).toLocaleString("en-US", { maximumFractionDigits: 3 }) + " " + x.Unit;
  return (
    <>
      <small>
        {t("Demo meter", "데모 사용량", "عداد تجريبي")} · <bdi>{x.Product}</bdi>
        {x.Linked && <> · <bdi>{x.Linked}</bdi></>}
        {x.Tag && <> · <bdi>customer={x.Tag}</bdi></>}
        {x.Manual && <> · {t("Manual mapping", "수동 매핑", "ربط يدوي")}</>}
      </small>
      <dl className="pf-breakdown">
        <div>
          <dt>{t("Direct cost", "직접 원가", "التكلفة المباشرة")} · <bdi>{units(x.Used)}</bdi></dt>
          <dd><bdi>{format(x.Direct)} USD</bdi></dd>
        </div>
        <div>
          <dt>{t("Shared cost", "공통 비용", "التكلفة المشتركة")} · {policyName(t, d.Policy ?? "usage")}<br /><bdi>{units(x.SharedUnits)}</bdi></dt>
          <dd><bdi>{format(x.Shared)} USD</bdi></dd>
        </div>
      </dl>
    </>
  );
}
