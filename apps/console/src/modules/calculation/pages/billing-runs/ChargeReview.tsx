import { useLocation } from "../../../../shared/navigation";
import { operationsSuffix } from "../../../../shared/scope-query";
import { useState } from "react";
import type { Locale } from "../../../../shared/types";
import type { Explanation } from "./explain-api";
import { Amount } from "./RunParts";
import { chargeDifference } from "./explain-model";

export function ChargeReview({l,data,exact,adjustment}:{adjustment?:{expanded:boolean;toggle:()=>void};l:Locale;data:Explanation;exact:boolean}) {
  const context = operationsSuffix(new URLSearchParams(useLocation().split("?")[1]));
  const [supplier, setSupplier] = useState("");
  const [target, setTarget] = useState("");
  const [mode, setMode] = useState("target");
  const t = (ko:string,en:string,ar:string) => l==="ko"?ko:l==="ar"?ar:en;
  const {top,bounds,lines,period} = data;
  const [sale] = top.charge;
  const [candidate] = top.candidates;
  if (data.withheld || !lines || !lines.totals.complete || bounds.truncated || bounds.accountsTruncated ||
      bounds.candidates!==1 || top.candidates.length!==1 || !candidate || top.charge.length!==1 || !sale ||
      top.status==="waived" || top.status==="invoiced" || top.items.some(i => i.stage==="issue" && i.state==="done")) return adjustment ? <>
    <button type="button" className="mw-edit" aria-expanded={adjustment.expanded} aria-controls="mw-adjustments" onClick={adjustment.toggle}>
      {t("조정 내역","Adjustments","التسويات")}
    </button>
  </> : null;
  const billed = candidate.basis==="billed" && candidate.cost && !candidate.converted && candidate.currency===sale.currency;
  const variance = billed ? chargeDifference(supplier,candidate.cost) : null;
  const calculated = chargeDifference(target,sale.amount,mode==="amount");
  const valid = calculated!==null && !(mode==="amount"?calculated:target).startsWith("-");
  const money = (value:string, currency = sale.currency) => <Amount amount={value} currency={currency} exact={exact} />;
  const invalid = t("금액과 소수점을 확인하세요.","Check the amount and decimal point.","تحقق من المبلغ والفاصلة العشرية.");
  const back = {"bill-month":period,"bill-contract":top.contract};
  const rates = new URLSearchParams({...back,view:"setup",record:"policy",contract:top.contract,lang:l});
  const contract = new URLSearchParams({...back,contract:top.contract,buyer:top.customer,on:period+"-01",lang:l});
  if (adjustment) return <>
      <button type="button" className="mw-edit" aria-expanded={adjustment.expanded} aria-controls="mw-adjustments" onClick={adjustment.toggle}><span aria-hidden="true">{adjustment.expanded ? "−" : "+"}</span> {adjustment.expanded ? t("입력 닫기","Close editor","إغلاق المحرر") : t("할인·추가 요금 입력","Add a discount or charge","إضافة خصم أو رسم")}</button>
  </>;
  return <section className="charge-review">
    <div className="charge-checks">
      <details>
        <summary>{t("공급사 청구액 비교","Compare supplier charges","مقارنة رسوم المورد")}{billed && <span><small>{t("원천 비용","Billed cost","التكلفة المفوترة")}</small>{money(candidate.cost)}</span>}</summary>
        {billed && <div className="supplier-diff">
          <strong><bdi>{period}</bdi> · <bdi>{data.layers.find(v=>v.candidate===candidate.id)?.providerName || data.layers.find(v=>v.candidate===candidate.id)?.provider}</bdi> · <bdi>{data.layers.find(v=>v.candidate===candidate.id)?.account}</bdi></strong>
          <p>{t("같은 기간·계정·세금 기준의 인보이스 금액을 입력하세요. 원천 비용과의 차이만 확인하며 저장하거나 고객에게 청구하지 않습니다.","Subtract billed cost from supplier charges for the same period, account and tax basis. Preview only. This does not save or change customer charges.","يُطرح مبلغ التكلفة من رسوم المورد لنفس الفترة والحساب والأساس الضريبي. للمعاينة فقط، دون حفظ أو تعديل رسوم العميل.")}</p>
          <label>{t("공급사 인보이스 금액","Supplier invoice amount","مبلغ فاتورة المورد")} ({sale.currency})
            <input dir="ltr" autoComplete="off" inputMode="decimal" maxLength={78} value={supplier} onChange={e=>setSupplier(e.target.value)} />
          </label>
          <output aria-live="polite">{t("원천 비용 대비 차액","Variance from billed cost","الفرق عن التكلفة المفوترة")} {supplier===""?"—":variance===null?invalid:money(variance)}</output>
        </div>}
        <a href={"#/reconciliation?"+new URLSearchParams({...back,lang:l}) + context}>{t("공급사 대사 열기","Open reconciliation","فتح المطابقة")}</a>
      </details>
      {!adjustment && <details>
        <summary>{t("고객 청구액 조정 미리보기","Preview a customer adjustment","معاينة تسوية العميل")}<span><small>{t("세전 청구액","Charge before tax","الرسوم قبل الضريبة")}</small>{money(sale.amount)}</span></summary>
        <p>{t("세전 금액 기준입니다. 입력값은 저장되지 않으며 청구액이나 승인 상태가 바뀌지 않습니다.","Before tax. This preview is not saved and does not change charges or approvals.","قبل الضريبة. لا تُحفظ المعاينة ولا تتغير الرسوم أو الموافقات.")}</p>
        <label>{t("입력 방식","Adjustment method","طريقة التسوية")}
          <select value={mode} onChange={e=>{setMode(e.target.value);setTarget("");}}>
            <option value="target">{t("목표 청구액","Target total","المبلغ المستهدف")}</option>
            <option value="amount">{t("일회성 추가 또는 차감","One-time charge or credit","رسم أو رصيد لمرة واحدة")}</option>
          </select>
        </label>
        <label>{mode==="amount"?t("조정액 · 차감은 음수","Adjustment · negative for credit","التسوية · قيمة سالبة للخصم"):t("목표액","Target","المبلغ المستهدف")} ({sale.currency})
          <input dir="ltr" autoComplete="off" inputMode="decimal" maxLength={78} value={target} onChange={e=>setTarget(e.target.value)} />
        </label>
        <output>{mode==="target"?t("필요한 조정액","Required adjustment","التسوية المطلوبة"):t("조정 후 예상액","Proposed total","الإجمالي المقترح")} {target===""?"—":!valid?invalid:money(calculated!)}</output>
      </details>}
    </div>
    <details className="contract-settings">
      <summary>{t("계약·요율 확인","Contract and rates","العقد والتعرفة")}</summary>
      <p><bdi>{period}</bdi> · <bdi>{top.contract}</bdi> · <bdi>{sale.currency}</bdi></p>
      <a href={"#/contracts?"+contract + context}>{t("계약 범위","Contract scope","نطاق العقد")}</a>
      <a href={"#/rates?"+rates + context}>{t("계약 요율 설정","Contract rates","تعرفة العقد")}</a>
    </details>
    </section>;
}
