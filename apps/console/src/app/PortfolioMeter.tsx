import { useEffect, useRef, useState } from "react";
import { Button } from "../shared/controls/Button";
import { useToast } from "../shared/toast/Toast";
import { Command, type FlowProps } from "./PortfolioFlow";
import { Grid, num } from "./PortfolioTable";
import { portfolioHeaders, type Account } from "./portfolio-model";
import { policyName, scopeLabels } from "./PortfolioEvidence";

type Totals = Record<"Service" | "Contract" | "Customer" | "Month", number>;
type Comparison = {
  Before: Totals;
  After: Totals;
  Scope: string;
  Method: string;
  OtherCustomers: number;
};

export function Pricing({ p, row }: { p: FlowProps; row: Account }) {
  const { data: d, t } = p;
  const dialog = useRef<HTMLDialogElement>(null);
  const [editing, edit] = useState(false);
  const rate = d.ContractRates?.[row.Contract];
  if (
    d.Profile !== "msp" ||
    d.Phase !== "open" ||
    d.Locked ||
    !d.Policy ||
    rate == null
  )
    return null;
  const label = t(
    "Edit markup and policy",
    "요율·배분 정책 변경",
    "تعديل الزيادة وسياسة التوزيع",
  );
  return (
    <>
      <Button
        type="button"
        size="compact"
        aria-haspopup="dialog"
        onClick={() => {
          edit(true);
          dialog.current?.showModal();
        }}
      >
        {label}
      </Button>
      <dialog
        className="pf-dialog pf-rate-dialog"
        ref={dialog}
        aria-label={label}
        onClose={(e) => {
          if (e.target === e.currentTarget) edit(false);
        }}
      >
        {editing && (
          <PricingForm
            p={p}
            row={row}
            monthly={d.Policy}
            originalRate={rate}
            label={label}
            close={() => dialog.current?.close()}
          />
        )}
      </dialog>
    </>
  );
}

function PricingForm({
  p,
  row,
  monthly,
  originalRate,
  label: heading,
  close,
}: {
  p: FlowProps;
  row: Account;
  monthly: string;
  originalRate: number;
  label: string;
  close: () => void;
}) {
  const { data: d, t, csrf } = p;
  const toast = useToast();
  const { Owner: owner, Contract: contract, Service: service } = row;
  const [rate, setRate] = useState(String(originalRate));
  const labels = scopeLabels(t);
  const [target, setTarget] = useState("contract");
  const targets: Record<string, string> = {
    customer: owner,
    contract,
    service,
    line: contract + "/" + service,
    month: d.Month,
  };
  const originalPolicy =
    target === "month"
      ? monthly
      : (d.Overrides?.[target + "/" + targets[target]] ?? "inherit");
  const [proposal, setPolicy] = useState<string>();
  const policy = proposal ?? originalPolicy;
  const [result, setResult] = useState<{ key: string; value?: Comparison }>();
  const valid = /^([0-9]{1,2}|100)$/.test(rate);
  const changed = policy !== originalPolicy || Number(rate) !== originalRate;
  const fields = {
    Customer: owner,
    Contract: contract,
    Rate: Number(rate),
    Policy: policy,
    PolicyScope: target,
    Service: service,
  };
  const key =
    valid && changed
      ? JSON.stringify({
          Action: "preview-pricing",
          Version: d.Version,
          Month: d.Month,
          ...fields,
        })
      : "";
  useEffect(() => {
    if (!key) return;
    const ac = new AbortController();
    const timer = window.setTimeout(async () => {
      try {
        const response = await fetch("/api/v1/demo/portfolio", {
          method: "POST",
          headers: portfolioHeaders(csrf),
          body: key,
          signal: ac.signal,
          redirect: "error",
        });
        if (!response.ok) throw Error();
        const value: Comparison = await response.json();
        if (!ac.signal.aborted) setResult({ key, value });
      } catch {
        if (!ac.signal.aborted) setResult({ key });
      }
    }, 180);
    return () => {
      window.clearTimeout(timer);
      ac.abort();
    };
  }, [key, csrf]);
  const preview = result?.key === key ? result.value : undefined;
  const label = t(
    "Shared cost allocation",
    "공통 비용 배분",
    "توزيع التكاليف المشتركة",
  );
  const customer = t("Customer", "고객", "العميل");
  const contractLabel = t("Contract", "계약", "العقد");
  const affected = t(
    "Other customers with a change",
    "청구액이 바뀌는 다른 고객",
    "عملاء آخرون تتغير رسومهم",
  );
  const scope = [
    ["Service", labels.line + " · " + service],
    ["Contract", contractLabel + " · " + contract],
    ["Customer", customer + " · " + owner],
    [
      "Month",
      t("All customers", "전체 고객", "جميع العملاء") + " · " + d.Month,
    ],
  ] as const;
  const title = t("Estimated charges", "예상 청구액", "الرسوم المتوقعة");
  const comparison = (
    <Grid
      title={title}
      t={t}
      head={[
        t("Scope", "적용 범위", "النطاق"),
        t("Current", "변경 전", "الحالي"),
        t("Proposed", "변경 후", "المقترح"),
        t("Difference", "차액", "الفرق"),
      ]}
      rows={scope.map(([id, name]) => ({
        id,
        cells: [
          name,
          num(preview?.Before[id] ?? null),
          num(preview?.After[id] ?? null),
          num(preview ? preview.After[id] - preview.Before[id] : null, true),
        ],
      }))}
    />
  );
  const context = (
    <div className="pf-rate-context">
      <strong>
        <bdi>{row.Customer}</bdi> · <bdi>{owner}</bdi>
      </strong>
      <span>
        {contractLabel} <bdi>{contract}</bdi> · <bdi>{service}</bdi> ·{" "}
        <bdi>{row.Account}</bdi>
      </span>
    </div>
  );
  return (
    <section className="pf-pricing" aria-label={title}>
      <div className="pf-row">
        <h2>
          {heading} <small>{d.Month} · USD</small>
        </h2>
        <Button type="button" size="compact" onClick={close}>
          {t("Close", "닫기", "إغلاق")}
        </Button>
      </div>
      {context}
      <div className="pf-tools pf-pricing-fields">
        <label>
          {t("Markup (%)", "계약 가산율 (%)", "نسبة الزيادة (%)")}
          <input
            data-rate=""
            type="number"
            dir="ltr"
            min="0"
            max="100"
            step="1"
            value={rate}
            aria-invalid={!valid}
            onChange={(e) => setRate(e.target.value)}
          />
        </label>
        <label>
          {t("Policy scope", "배분 정책 범위", "نطاق سياسة التوزيع")}
          <select
            data-policy-scope=""
            value={target}
            onChange={(e) => {
              setTarget(e.target.value);
              setPolicy(undefined);
            }}
          >
            {Object.entries(labels).map(([id, name]) => (
              <option key={id} value={id}>
                {name}
              </option>
            ))}
          </select>
        </label>
        <label>
          {label}
          <select
            data-policy=""
            value={policy}
            onChange={(e) => setPolicy(e.target.value)}
          >
            {(target === "month"
              ? ["usage", "equal"]
              : ["inherit", "usage", "equal"]
            ).map((id) => (
              <option key={id} value={id}>
                {policyName(t, id)}
              </option>
            ))}
          </select>
        </label>
      </div>
      <small>
        {t(
          "Markup covers the contract. Changes can shift charges for others sharing the same pool. Totals include allocations outside the filters.",
          "가산율은 계약 전체에 적용됩니다. 같은 공통 비용을 나누는 다른 고객의 청구액도 달라질 수 있습니다. 아래 금액은 필터 밖의 배분도 포함합니다.",
          "تشمل الزيادة العقد بالكامل. قد تتغير رسوم عملاء آخرين يتقاسمون التكلفة نفسها. تشمل المبالغ التوزيعات خارج التصفية.",
        )}
      </small>
      <details className="pf-policy-help">
        <summary>
          {t(
            "Policy priority and weights",
            "정책 우선순위와 배분 기준",
            "أولوية السياسات وأوزان التوزيع",
          )}
        </summary>
        <p>{Object.values(labels).join(" → ")}</p>
        <p>
          {t(
            "The first explicit rule wins. Inherit removes this override. Costs are pooled by billing account, provider service and usage unit. Usage weights reflect actual consumption. Equal weights use the average per customer. The shared total is divided in proportion to those weights.",
            "왼쪽부터 처음 설정된 정책을 적용합니다. 상위 정책 따르기를 저장하면 해당 범위의 설정을 해제합니다. 청구 계정·공급사 서비스·사용량 단위가 같은 항목끼리 나눕니다. 사용량 비례는 실제 사용량을, 균등은 고객당 평균 사용량을 가중치로 사용해 공통 비용을 나눕니다.",
            "تسري أول سياسة محددة. تحفظ الوراثة بإزالة التخصيص. تُجمع التكاليف حسب حساب الفوترة وخدمة المزوّد ووحدة الاستهلاك، ثم تُوزّع حسب الأوزان. وزن الاستهلاك هو الاستخدام الفعلي ووزن التساوي هو متوسط الاستخدام لكل عميل.",
          )}
        </p>
      </details>
      <div aria-live="polite" aria-busy={!!key && result?.key !== key}>
        {!valid ? (
          <p role="alert">
            {t(
              "Enter a whole percentage from 0 to 100.",
              "가산율은 0부터 100까지 정수로 입력하세요.",
              "أدخل نسبة صحيحة بين 0 و100.",
            )}
          </p>
        ) : !changed ? null : result?.key !== key ? (
          <span role="status">
            {t("Calculating…", "계산 중…", "جارٍ الحساب…")}
          </span>
        ) : !preview ? (
          <p role="alert">
            {t(
              "Refresh to recalculate.",
              "새로 고침 후 다시 계산하세요.",
              "حدّث الصفحة لإعادة الحساب.",
            )}
          </p>
        ) : (
          <>
            <div className="pf-tools">
              {" "}
              <div className="pf-policy-info">
                {t(
                  "Effective for this service",
                  "선택 서비스 적용 정책",
                  "السياسة الفعلية للخدمة",
                )}
                <strong data-applied-policy="">
                  {preview
                    ? labels[preview.Scope] +
                      " · " +
                      policyName(t, preview.Method)
                    : "—"}
                </strong>
              </div>
              <div className="pf-policy-info">
                {affected}
                <strong data-affected="">
                  {preview?.OtherCustomers.toLocaleString() ?? "—"}
                </strong>
              </div>
            </div>
            {comparison}
          </>
        )}
      </div>
      <div className="pf-tools pf-pricing-actions">
        <Button
          type="button"
          size="compact"
          blocked={!changed && valid}
          onClick={() => {
            setRate(String(originalRate));
            setPolicy(undefined);
          }}
        >
          {t("Revert changes", "변경 취소", "التراجع عن التغييرات")}
        </Button>
        <Command
          p={p}
          action="pricing"
          label={t("Save changes", "변경 저장", "حفظ التغييرات")}
          fields={fields}
          disabled={!preview || !changed}
          onComplete={() => {
            toast.show({
              tone: "success",
              message: t(
                "Pricing saved.",
                "청구 설정을 저장했습니다.",
                "تم حفظ إعدادات الفوترة.",
              ),
            });
            close();
            p.reload();
          }}
        >
          <strong>
            <bdi>{d.Month}</bdi> · USD
          </strong>
          {context}
          {Number(rate) !== originalRate && (
            <span>
              {t("Contract markup", "계약 가산율", "نسبة الزيادة التعاقدية")} ·{" "}
              <bdi>{contract}</bdi> ·{" "}
              <bdi dir="ltr">
                {originalRate}% → {rate}%
              </bdi>
            </span>
          )}
          {policy !== originalPolicy && (
            <span>
              {labels[target]} · <bdi>{targets[target]}</bdi> · {label} ·{" "}
              {policyName(t, originalPolicy)} → {policyName(t, policy)}
            </span>
          )}
          {preview && (
            <span>
              {affected} · {preview.OtherCustomers}
            </span>
          )}
          {preview && comparison}
        </Command>
      </div>
    </section>
  );
}
