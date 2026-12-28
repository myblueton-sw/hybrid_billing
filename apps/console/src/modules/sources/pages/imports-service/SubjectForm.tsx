import { LiveFilterForm } from "../../../../shared/controls/LiveFilterForm";
import { useState, type FormEvent } from "react";
import type { Locale } from "../../../../shared/types";
import { text as t } from "../../../../shared/copy";
import { idPattern } from "../../../../shared/preservation/model";
import { Button } from "../../../../shared/controls/Button";
import type { Subject } from "./api";
import { ic } from "./copy";
import { validPeriod } from "./model";

const blank = { provider: "", scope: "", period: "" };
const fields = ["provider", "scope", "period"] as const;

export function SubjectForm({ l, subject, onChange, prefix = "ik" }: {
  l: Locale; subject: Subject | null; onChange: (s: Subject | null) => void; prefix?: "ik" | "nz";
}) {
  const [draft, setDraft] = useState(subject ?? blank);
  const [shown, setShown] = useState(subject);
  const [submitted, setSubmitted] = useState(false);
  if (shown !== subject) {
    setShown(subject);
    setDraft(subject ?? blank);
    setSubmitted(false);
  }
  const value = { provider: draft.provider.trim(), scope: draft.scope.trim(), period: draft.period.trim() };
  const invalid = (name: keyof Subject) => name === "period"
    ? !validPeriod(value.period)
    : !idPattern.test(value[name]);
  const id = prefix + "-subject-";
  const submit = (event: FormEvent) => {
    event.preventDefault();
    const first = fields.find(invalid);
    if (first) {
      setSubmitted(fields.some(name=>!!value[name] && invalid(name)));
      if (fields.every(name=>!value[name]) && subject) onChange(null);
      return;
    }
    setSubmitted(false);
    onChange(value);
  };
  const labels = { provider: ic.provider(l), scope: ic.scope(l), period: t(l,"Billing month","청구 월","شهر الفوترة") };
  return <LiveFilterForm className="list-filters ik-subject" noValidate onSubmit={submit} aria-label={ic.subject(l)}>
    <div className="list-filter-grid">
      {fields.map(name => {
        const error = submitted && !!value[name] && invalid(name);
        return <div className="service-field" key={name}>
          <label htmlFor={id+name}>{labels[name]}</label>
          <input id={id+name} type={name==="period" ? "month" : "text"} required dir="ltr" autoComplete="off" spellCheck={false}
            placeholder={name==="period" ? "YYYY-MM" : name==="provider" ? t(l,"Provider ID","공급자 ID","معرّف المزوّد") : t(l,"Account ID","계정 ID","معرّف الحساب")}
            value={draft[name]} aria-invalid={error || undefined} aria-describedby={error ? id+name+"-error" : undefined}
            onChange={e=>setDraft({...draft,[name]:e.target.value})}/>
        </div>;
      })}
    </div>
    <div className="live-buttons">
      {subject && <Button data-reset="" onClick={()=>{setSubmitted(false);setDraft(blank);onChange(null);document.getElementById(id+"provider")?.focus();}}>{ic.allSubjects(l)}</Button>}
    </div>
    {submitted && fields.filter(name=>!!value[name] && invalid(name)).map(name=><p role="alert" key={name} className="service-field-error" id={id+name+"-error"}>
      {name==="period" ? t(l,"Choose a billing month.","청구 월을 선택하세요.","اختر شهر الفوترة.") :
        t(l,"Enter a valid "+labels[name]+" ID.",labels[name]+" ID를 확인하세요.","تحقق من معرّف "+labels[name]+".")}
    </p>)}
  </LiveFilterForm>;
}
