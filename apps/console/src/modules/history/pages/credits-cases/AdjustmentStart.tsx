import { useState } from "react";
import type { Locale } from "../../../../shared/types";
import { Amount } from "../../../calculation/pages/billing-runs/RunParts";
import { currencyDigits } from "../../../calculation/pages/billing-runs/runs-model";
import { quoteEdit } from "./scoped-edit";
import { rationaleProblem } from "../../../../shared/preservation/model";
import { editKind, EntryHint, EntryNote, EntryTypeField, rateOnly, type EntryType } from "./EntryFields";

import { PreviousEntries, type EntryInput, type HistoryScope } from "./PreviousEntries";
import { EntryAlias, invalidAlias } from "./EntryFields";
export type { EntryInput };

import type { RateBase } from "../../../calculation/pages/billing-runs/runs-api";

export function AdjustmentStart({ l, rateBase, total, currency, history, onContinue, onDirty }: {
  rateBase?:RateBase; l: Locale; history:HistoryScope; total: string; currency: string;
  onContinue: (value: EntryInput) => void; onDirty: (dirty: boolean) => void;
}) {
  const t = (ko: string, en: string, ar: string) => l === "ko" ? ko : l === "ar" ? ar : en;
  const [type, setType] = useState<EntryType>("general");
  const [input, setInput] = useState("");
  const [note, setNote] = useState("");
  const [alias,setAlias]=useState("");
  const [method,setMethod]=useState<EntryInput["method"]>("fixed");
  const rate = method!=="fixed";
  const deferred = rate && !rateBase || type==="target_total";
  const unsupported = rateOnly(type) && rateBase?.bundle;
  const kind = editKind(type);
  const quote = deferred || unsupported ? null : quoteEdit(kind,input,rate,rateBase?.amount??total,total,rateBase?.amount??total,rateBase?.scale??currencyDigits(currency),rateBase?.mode);
  const valid = deferred && rate ? /^(?:[1-9]\d?|0)(?:\.\d{1,4})?$/.test(input) && /[1-9]/.test(input) : !deferred ? !!quote : /^(0|[1-9]\d{0,29})(\.\d{1,4})?$/.test(input) && /[1-9]/.test(input);
  const inputLabel = type==="target_total" ? t("변경 후 항목 금액","Target line total","إجمالي البند المستهدف")
    : !rate ? t("금액","Amount","المبلغ")
    : type==="once" ? t("추가 요율","Surcharge rate","نسبة الرسوم الإضافية")
    : t("할인율","Discount rate","نسبة الخصم");
  const ready = valid && !invalidAlias(alias) && !rationaleProblem(note);
  return <>
    <PreviousEntries l={l} history={history} apply={v=>{
      setType(v.type);setInput(v.input);setMethod(v.method);setNote(v.note);setAlias(v.alias);onDirty(true);
    }}/>
    <form className="adjustment-start" onSubmit={e => {
    e.preventDefault();
    if (ready) onContinue({type,input,alias:alias.trim(),method,note:note.trim()});
  }}>
    <EntryTypeField l={l} type={type} scoped={type==="target_total"} change={v=>{setType(v);setMethod(rateOnly(v)?"percent":"fixed");setInput("");onDirty(!!alias || !!note);}}/>
    {(type==="general"||type==="once")&&<label className="entry-field">{t("계산 방식","Calculation","طريقة الحساب")}
      <select value={method} onChange={e=>{setMethod(e.target.value as EntryInput["method"]);setInput("");onDirty(!!note||!!alias)}}>
        <option value="fixed">{currency}</option>
        {rateBase?<option value="scope">{t("전체 사용료","Total usage","إجمالي الاستخدام")} %</option>:null}
        <option value="percent">{t("항목","Line","البند")} %</option>
      </select>
    </label>}
    <label className="entry-amount">
      <span>{inputLabel}</span>
      <span className="entry-value" dir="ltr">
        <span aria-hidden="true">{kind === "target_total" ? "" : kind === "discount" ? "−" : "+"}</span>
        <input aria-describedby="entry-feedback" aria-invalid={!!input && !valid} inputMode="decimal" autoComplete="off" required maxLength={35} value={input}
          onChange={e => {setInput(e.target.value); onDirty(!!e.target.value || !!note || !!alias);}}/>
        <small>{rate ? "%" : currency}</small>
      </span>
    </label>
    <EntryNote l={l} note={note} change={v=>{setNote(v);onDirty(!!input || !!v || !!alias);}}/>
    <EntryAlias l={l} value={alias} change={v=>{setAlias(v);onDirty(!!v||!!input||!!note)}}/>
    <output aria-live="polite">
      {quote && <bdi>{rate && rateBase ? <><Amount currency={currency} amount={rateBase.amount} exact/> × {input}% · </>:null}<Amount amount={quote.delta} currency={currency} exact/></bdi>}
      <span>{t("예상 세전 합계", "Estimated subtotal", "الإجمالي المتوقع قبل الضريبة")}</span>
      <strong>{deferred ? t("서비스 선택 후", "After selection", "بعد الاختيار") : !quote ? "—" : <Amount amount={quote?.net ?? total} currency={currency} exact={false}/>}</strong>
    </output>
    <button className="entry-next" disabled={!ready}>{t("초안 검토", "Review draft", "مراجعة المسودة")}</button>
    <div className="adjustment-hint" id="entry-feedback">
      {unsupported?<span role="alert">{t("묶음 요금은 일반 할인만 적용할 수 있습니다.","Use a general discount for a bundled charge.","استخدم خصمًا عامًا للرسوم المجمعة.")}</span>:input && !valid ? <span role="alert">{rate
        ? t("0% 초과 100% 미만, 소수점 이하 4자리까지 입력하세요.", "Enter a rate above 0% and below 100%, up to four decimal places.", "أدخل نسبة أكبر من صفر وأقل من 100٪ حتى أربع منازل عشرية.")
        : t("통화 자릿수에 맞는 양수를 입력하세요. 할인 후 합계는 0보다 커야 합니다.", "Enter a positive amount with valid currency precision. Keep the total positive.", "أدخل مبلغًا موجبًا بدقة العملة. يجب أن يبقى الإجمالي موجبًا.")}</span>
        : !input || !note.trim() ? t("금액 또는 요율과 항목 설명을 입력하세요.","Enter an amount or rate and a description.","أدخل المبلغ أو النسبة ووصف البند.") : <EntryHint l={l} type={type}/>}
      {!rateBase && !input && !note && !alias && <button type="button" onClick={() => onContinue({type,input,note,alias,method})}>{t("금액 없이 초안 시작", "Start draft without an amount", "بدء مسودة دون مبلغ")}</button>}
    </div>
  </form></>;
}
